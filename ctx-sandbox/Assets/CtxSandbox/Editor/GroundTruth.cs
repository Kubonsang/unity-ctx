using System;
using System.Collections.Generic;
using System.Globalization;
using System.IO;
using System.Linq;
using UnityEditor;
using UnityEditor.SceneManagement;
using UnityEngine;
using UnityEngine.SceneManagement;
using Object = UnityEngine.Object;

namespace CtxSandbox.EditorTools
{
    // GroundTruth records how Unity itself reads the sandbox, for unity-ctx's
    // tests to compare against:
    //
    //   Unity -batchmode -nographics -quit -projectPath ctx-sandbox
    //         -executeMethod CtxSandbox.EditorTools.GroundTruth.Run -ctxRunId <id>
    //
    // Output under GroundTruth/ (all paths project-relative, keys in a fixed
    // order, so the same project gives the same bytes):
    //   assets/<path under Assets>.json   every object Unity loads from each
    //                                     generated file, with its serialized
    //                                     properties and prefab overrides
    //   checks/nested_fileid.json         how nested-prefab objects' fileIDs
    //                                     relate to their source and instance
    //   roundtrip.json                    Unity's reading of the files
    //                                     unity-ctx wrote (when sandboxctl
    //                                     prepared them in this run)
    //   manifest.json                     versions, run id, file list
    // The input-file hashes are written afterwards by `sandboxctl verify`.
    public static class GroundTruth
    {
        public const int SchemaVersion = 1;
        // Bump when the output format changes.
        public const int ExtractorVersion = 1;

        const string GeneratedRoot = "Assets/Generated";
        const string RoundTripExpect = CtxRun.GroundTruthDir + "/_run/roundtrip-expect.json";

        static readonly string[] Extensions = { ".unity", ".prefab", ".asset", ".mat" };

        public static void Run()
        {
            var run = CtxRun.Begin("extract");
            var summary = new JObject();
            try
            {
                foreach (string dir in new[] { "assets", "checks" })
                {
                    string full = CtxRun.Full(CtxRun.GroundTruthDir + "/" + dir);
                    if (Directory.Exists(full))
                    {
                        Directory.Delete(full, true);
                    }
                }

                List<string> files = AssetFiles(GeneratedRoot);
                var written = new List<object>();
                foreach (string file in files)
                {
                    string name = file;
                    run.Run(name, () =>
                    {
                        JObject data = ExtractFile(name);
                        string rel = name.Substring("Assets/".Length);
                        CtxRun.WriteJson(CtxRun.GroundTruthDir + "/assets/" + rel + ".json", data);
                        written.Add(rel);
                        return "OK";
                    });
                }

                JObject nested = null;
                run.Run("nested_fileid", () =>
                {
                    nested = NestedFileIdCheck(files);
                    CtxRun.WriteJson(CtxRun.GroundTruthDir + "/checks/nested_fileid.json", nested);
                    return "OK";
                });

                JObject roundTrip = null;
                run.Run("roundtrip", () =>
                {
                    roundTrip = RoundTrip.Check(RoundTripExpect, run.RunId);
                    if (roundTrip == null)
                    {
                        return "SKIPPED no roundtrip-expect.json for this run";
                    }
                    CtxRun.WriteJson(CtxRun.GroundTruthDir + "/roundtrip.json", roundTrip);
                    return "OK";
                });

                var manifest = new JObject()
                    .Add("schema_version", SchemaVersion)
                    .Add("extractor_version", ExtractorVersion)
                    .Add("run_id", run.RunId)
                    .Add("unity_version", Application.unityVersion)
                    .Add("files", written);
                if (nested != null)
                {
                    manifest.Add("nested_fileid", nested.Fields.First(f => f.Key == "summary").Value);
                }
                if (roundTrip != null)
                {
                    manifest.Add("roundtrip", roundTrip.Fields.First(f => f.Key == "summary").Value);
                }
                CtxRun.WriteJson(CtxRun.GroundTruthDir + "/manifest.json", manifest);
                summary.Add("files", written.Count);
            }
            catch (Exception e)
            {
                run.Error("extract", e);
            }
            run.Finish(summary);
        }

        // AssetFiles lists the serialized files under a folder, sorted
        // ordinally with "/" separators.
        static List<string> AssetFiles(string root)
        {
            var files = new List<string>();
            string full = CtxRun.Full(root);
            if (!Directory.Exists(full))
            {
                return files;
            }
            foreach (string path in Directory.GetFiles(full, "*", SearchOption.AllDirectories))
            {
                if (Array.IndexOf(Extensions, Path.GetExtension(path)) < 0)
                {
                    continue;
                }
                string rel = path.Substring(CtxRun.ProjectRoot.Length + 1).Replace('\\', '/');
                files.Add(rel);
            }
            files.Sort(string.CompareOrdinal);
            return files;
        }

        public static JObject ExtractFile(string path)
        {
            List<Object> objects = path.EndsWith(".unity", StringComparison.Ordinal) ? SceneObjects(path) : AssetObjects(path);
            var records = new List<object>();
            var instances = new List<object>();
            foreach (Object obj in objects)
            {
                records.Add(Describe(obj));
                var go = obj as GameObject;
                if (go != null && IsOutermostInstanceRoot(go))
                {
                    instances.Add(DescribeInstance(go));
                }
            }
            return new JObject()
                .Add("path", path)
                .Add("guid", AssetDatabase.AssetPathToGUID(path))
                .Add("objects", records)
                .Add("prefab_instances", instances);
        }

        // SceneObjects opens a scene and lists every GameObject (inactive ones
        // too) depth-first in hierarchy order, each followed by its components.
        public static List<Object> SceneObjects(string path)
        {
            Scene scene = EditorSceneManager.OpenScene(path, OpenSceneMode.Single);
            var objects = new List<Object>();
            foreach (GameObject root in scene.GetRootGameObjects())
            {
                AddHierarchy(root, objects);
            }
            return objects;
        }

        static void AddHierarchy(GameObject go, List<Object> objects)
        {
            objects.Add(go);
            foreach (Component component in go.GetComponents<Component>())
            {
                if (component != null)
                {
                    objects.Add(component);
                }
            }
            foreach (Transform child in go.transform)
            {
                AddHierarchy(child.gameObject, objects);
            }
        }

        // AssetObjects lists every object Unity loads from a prefab or asset
        // file, ordered by local file id.
        public static List<Object> AssetObjects(string path)
        {
            var objects = AssetDatabase.LoadAllAssetsAtPath(path).Where(o => o != null).ToList();
            objects.Sort((a, b) => LocalId(a).CompareTo(LocalId(b)));
            return objects;
        }

        public static long LocalId(Object obj)
        {
            string guid;
            long localId;
            return obj != null && AssetDatabase.TryGetGUIDAndLocalFileIdentifier(obj, out guid, out localId) ? localId : 0;
        }

        static bool IsOutermostInstanceRoot(GameObject go)
        {
            try
            {
                return PrefabUtility.IsOutermostPrefabInstanceRoot(go);
            }
            catch (Exception)
            {
                return false;
            }
        }

        // Id identifies an object the way unity-ctx can: for an asset object
        // its local file id; for a scene object the GlobalObjectId's target
        // object id (the object's fileID in the scene, or in its source prefab
        // when prefab_instance is set) and target prefab id.
        public static JObject Id(Object obj)
        {
            if (obj == null)
            {
                return null;
            }
            GlobalObjectId gid = GlobalObjectId.GetGlobalObjectIdSlow(obj);
            var id = new JObject().Add("global_id", gid.ToString());
            string assetPath = AssetDatabase.GetAssetPath(obj);
            if (!string.IsNullOrEmpty(assetPath))
            {
                id.Add("asset", assetPath).Add("file_id", LocalId(obj));
            }
            else
            {
                id.Add("file_id", (long)gid.targetObjectId);
                if (gid.targetPrefabId != 0)
                {
                    id.Add("prefab_instance", (long)gid.targetPrefabId);
                }
            }
            return id;
        }

        static JObject Describe(Object obj)
        {
            var record = new JObject()
                .Add("id", Id(obj))
                .Add("type", obj.GetType().FullName)
                .Add("name", obj.name);

            var go = obj as GameObject;
            var component = obj as Component;
            if (go != null)
            {
                record.Add("path", HierarchyPath(go.transform))
                    .Add("parent", go.transform.parent != null ? Id(go.transform.parent.gameObject) : null)
                    .Add("sibling_index", go.transform.GetSiblingIndex())
                    .Add("active_self", go.activeSelf)
                    .Add("tag", go.tag)
                    .Add("layer", go.layer);
            }
            else if (component != null)
            {
                record.Add("game_object", Id(component.gameObject));
                var behaviour = component as Behaviour;
                if (behaviour != null)
                {
                    record.Add("enabled", behaviour.enabled);
                }
            }
            string script = ScriptPath(obj);
            if (script != null)
            {
                record.Add("script", script);
            }
            record.Add("prefab", PrefabFacts(obj));
            record.Add("properties", Properties(obj));
            return record;
        }

        static string HierarchyPath(Transform t)
        {
            var names = new List<string>();
            for (; t != null; t = t.parent)
            {
                names.Add(t.name);
            }
            names.Reverse();
            return string.Join("/", names);
        }

        static string ScriptPath(Object obj)
        {
            MonoScript script = null;
            var mb = obj as MonoBehaviour;
            var so = obj as ScriptableObject;
            if (mb != null)
            {
                script = MonoScript.FromMonoBehaviour(mb);
            }
            else if (so != null)
            {
                script = MonoScript.FromScriptableObject(so);
            }
            return script != null ? AssetDatabase.GetAssetPath(script) : null;
        }

        static JObject PrefabFacts(Object obj)
        {
            var facts = new JObject();
            try
            {
                bool partOfInstance = PrefabUtility.IsPartOfPrefabInstance(obj);
                facts.Add("part_of_instance", partOfInstance);
                var component = obj as Component;
                var go = obj as GameObject;
                if (component != null)
                {
                    facts.Add("added", PrefabUtility.IsAddedComponentOverride(component));
                }
                else if (go != null)
                {
                    facts.Add("added", PrefabUtility.IsAddedGameObjectOverride(go));
                }
                if (partOfInstance)
                {
                    facts.Add("source", Id(PrefabUtility.GetCorrespondingObjectFromSource(obj)));
                    facts.Add("instance", Id(PrefabUtility.GetPrefabInstanceHandle(obj)));
                    facts.Add("source_asset", PrefabUtility.GetPrefabAssetPathOfNearestInstanceRoot(obj));
                }
            }
            catch (Exception e)
            {
                facts.Add("error", CtxRun.Sanitize(e.GetType().Name + ": " + e.Message));
            }
            return facts;
        }

        static JObject DescribeInstance(GameObject root)
        {
            var record = new JObject()
                .Add("root", Id(root))
                .Add("instance", Id(PrefabUtility.GetPrefabInstanceHandle(root)))
                .Add("source_asset", PrefabUtility.GetPrefabAssetPathOfNearestInstanceRoot(root));
            try
            {
                var modifications = new List<object>();
                PropertyModification[] mods = PrefabUtility.GetPropertyModifications(root);
                if (mods != null)
                {
                    foreach (PropertyModification mod in mods)
                    {
                        modifications.Add(new JObject()
                            .Add("target", Id(mod.target))
                            .Add("property", mod.propertyPath)
                            .Add("value", mod.value)
                            .Add("object", mod.objectReference != null ? Id(mod.objectReference) : null));
                    }
                }
                record.Add("modifications", modifications);
                record.Add("added_components", PrefabUtility.GetAddedComponents(root).Select(a => (object)Id(a.instanceComponent)).ToList());
                record.Add("added_game_objects", PrefabUtility.GetAddedGameObjects(root).Select(a => (object)Id(a.instanceGameObject)).ToList());
                record.Add("removed_components", PrefabUtility.GetRemovedComponents(root).Select(r => (object)Id(r.assetComponent)).ToList());
            }
            catch (Exception e)
            {
                record.Add("error", CtxRun.Sanitize(e.GetType().Name + ": " + e.Message));
            }
            return record;
        }

        // Properties walks every serialized property in order. Containers
        // (vectors, lists, nested classes) are listed with their type and then
        // entered; strings are not entered.
        public static List<object> Properties(Object obj)
        {
            var list = new List<object>();
            var serialized = new SerializedObject(obj);
            SerializedProperty it = serialized.GetIterator();
            bool enter = true;
            while (it.Next(enter))
            {
                var prop = new JObject().Add("path", it.propertyPath).Add("type", it.propertyType.ToString());
                AddValue(prop, it);
                list.Add(prop);
                enter = it.hasChildren && it.propertyType != SerializedPropertyType.String;
            }
            return list;
        }

        static void AddValue(JObject prop, SerializedProperty it)
        {
            switch (it.propertyType)
            {
                case SerializedPropertyType.Integer:
                    prop.Add("value", it.longValue);
                    break;
                case SerializedPropertyType.LayerMask:
                case SerializedPropertyType.Character:
                case SerializedPropertyType.ArraySize:
                    prop.Add("value", (long)it.intValue);
                    break;
                case SerializedPropertyType.Enum:
                    prop.Add("value", (long)it.intValue);
                    break;
                case SerializedPropertyType.Boolean:
                    prop.Add("value", it.boolValue);
                    break;
                case SerializedPropertyType.Float:
                    prop.Add("value", it.type == "double" ? it.doubleValue : (double)it.floatValue);
                    break;
                case SerializedPropertyType.String:
                    prop.Add("value", it.stringValue);
                    break;
                case SerializedPropertyType.ObjectReference:
                case SerializedPropertyType.ExposedReference:
                    Object target = it.objectReferenceValue;
                    if (target != null)
                    {
                        prop.Add("ref", Id(target));
                    }
                    else
                    {
                        prop.Add("ref", null);
                        prop.Add("missing", it.objectReferenceInstanceIDValue != 0);
                    }
                    break;
                case SerializedPropertyType.ManagedReference:
                    prop.Add("managed_type", it.managedReferenceFullTypename);
                    break;
            }
        }

        // NestedFileIdCheck tests, for every object a prefab asset gets from a
        // nested prefab instance, whether its local file id equals
        // (source file id XOR instance file id) & 0x7FFFFFFFFFFFFFFF.
        static JObject NestedFileIdCheck(List<string> files)
        {
            var cases = new List<object>();
            int checkedCount = 0;
            int matched = 0;
            foreach (string path in files)
            {
                if (!path.EndsWith(".prefab", StringComparison.Ordinal))
                {
                    continue;
                }
                foreach (Object obj in AssetObjects(path))
                {
                    if (!PrefabUtility.IsPartOfPrefabInstance(obj))
                    {
                        continue;
                    }
                    Object source = PrefabUtility.GetCorrespondingObjectFromSource(obj);
                    Object instance = PrefabUtility.GetPrefabInstanceHandle(obj);
                    if (source == null || instance == null)
                    {
                        continue;
                    }
                    long local = LocalId(obj);
                    long sourceId = LocalId(source);
                    long instanceId = LocalId(instance);
                    long predicted = (sourceId ^ instanceId) & 0x7FFFFFFFFFFFFFFF;
                    checkedCount++;
                    if (predicted == local)
                    {
                        matched++;
                    }
                    cases.Add(new JObject()
                        .Add("file", path)
                        .Add("type", obj.GetType().FullName)
                        .Add("file_id", local)
                        .Add("source_asset", AssetDatabase.GetAssetPath(source))
                        .Add("source_file_id", sourceId)
                        .Add("instance_file_id", instanceId)
                        .Add("xor_matches", predicted == local));
                }
            }
            return new JObject()
                .Add("summary", new JObject().Add("checked", checkedCount).Add("matched", matched))
                .Add("cases", cases);
        }
    }

    // RoundTrip checks the files `sandboxctl roundtrip prepare` wrote with
    // unity-ctx under Assets/_RoundTrip: that Unity imports each without
    // errors, that the written values read back as expected, and whether
    // Unity's own re-serialization changes the text.
    public static class RoundTrip
    {
        [Serializable]
        public class Expectations
        {
            public string run_id;
            public Case[] cases;
        }

        // kind: int | float | bool | string (property compared with value),
        // parent (value is the parent Transform's file id, 0 for the scene
        // root), absent (no object has file_id).
        [Serializable]
        public class Case
        {
            public string id;
            public string file;
            public long file_id;
            public long prefab_instance;
            public string property;
            public string kind;
            public string value;
        }

        public static JObject Check(string expectPath, string runId)
        {
            string full = CtxRun.Full(expectPath);
            if (!File.Exists(full))
            {
                return null;
            }
            var expect = JsonUtility.FromJson<Expectations>(File.ReadAllText(full));
            if (expect == null || expect.run_id != runId || expect.cases == null)
            {
                return null;
            }

            var files = expect.cases.Select(c => c.file).Distinct().OrderBy(f => f, StringComparer.Ordinal).ToList();
            var fileResults = new List<object>();
            var caseResults = new List<object>();
            int passed = 0;
            int failed = 0;
            foreach (string file in files)
            {
                var result = new JObject().Add("file", file);
                result.Add("import_messages", Import(file));

                List<Object> objects = file.EndsWith(".unity", StringComparison.Ordinal)
                    ? GroundTruth.SceneObjects(file)
                    : GroundTruth.AssetObjects(file);
                foreach (Case c in expect.cases.Where(c => c.file == file))
                {
                    string actual;
                    bool ok = Evaluate(c, objects, out actual);
                    if (ok)
                    {
                        passed++;
                    }
                    else
                    {
                        failed++;
                    }
                    caseResults.Add(new JObject()
                        .Add("id", c.id)
                        .Add("file", c.file)
                        .Add("expected", c.value)
                        .Add("actual", actual)
                        .Add("ok", ok));
                }

                EditorSceneManager.NewScene(NewSceneSetup.EmptyScene, NewSceneMode.Single);
                result.Add("reserialize", Reserialize(file));
                fileResults.Add(result);
            }

            return new JObject()
                .Add("summary", new JObject()
                    .Add("files", files.Count)
                    .Add("cases", expect.cases.Length)
                    .Add("passed", passed)
                    .Add("failed", failed))
                .Add("files", fileResults)
                .Add("cases", caseResults);
        }

        // Import re-imports a file and returns the warnings and errors Unity
        // logged meanwhile.
        static List<object> Import(string file)
        {
            var messages = new List<object>();
            Application.LogCallback collect = (condition, stackTrace, type) =>
            {
                if (type != LogType.Log)
                {
                    messages.Add(type + ": " + CtxRun.Sanitize(condition));
                }
            };
            Application.logMessageReceived += collect;
            try
            {
                AssetDatabase.ImportAsset(file, ImportAssetOptions.ForceUpdate);
            }
            finally
            {
                Application.logMessageReceived -= collect;
            }
            return messages;
        }

        static bool Evaluate(Case c, List<Object> objects, out string actual)
        {
            Object target = objects.FirstOrDefault(o => Matches(o, c));
            if (c.kind == "absent")
            {
                actual = target == null ? "absent" : "present";
                return target == null;
            }
            if (target == null)
            {
                actual = "object not found";
                return false;
            }
            if (c.kind == "parent")
            {
                Transform t = target as Transform;
                if (t == null)
                {
                    actual = "not a Transform: " + target.GetType().Name;
                    return false;
                }
                long parent = 0;
                if (t.parent != null)
                {
                    JObject id = GroundTruth.Id(t.parent);
                    parent = (long)id.Fields.First(f => f.Key == "file_id").Value;
                }
                actual = parent.ToString(CultureInfo.InvariantCulture);
                return actual == c.value;
            }

            SerializedProperty prop = new SerializedObject(target).FindProperty(c.property);
            if (prop == null)
            {
                actual = "property not found";
                return false;
            }
            switch (c.kind)
            {
                case "int":
                    actual = prop.longValue.ToString(CultureInfo.InvariantCulture);
                    return actual == c.value;
                case "float":
                    actual = prop.floatValue.ToString("R", CultureInfo.InvariantCulture);
                    return prop.floatValue == float.Parse(c.value, CultureInfo.InvariantCulture);
                case "bool":
                    actual = prop.boolValue ? "true" : "false";
                    return actual == c.value;
                case "string":
                    actual = prop.stringValue;
                    return actual == c.value;
                default:
                    actual = "unknown kind " + c.kind;
                    return false;
            }
        }

        static bool Matches(Object obj, Case c)
        {
            string assetPath = AssetDatabase.GetAssetPath(obj);
            if (!string.IsNullOrEmpty(assetPath))
            {
                return c.prefab_instance == 0 && GroundTruth.LocalId(obj) == c.file_id;
            }
            GlobalObjectId gid = GlobalObjectId.GetGlobalObjectIdSlow(obj);
            return (long)gid.targetObjectId == c.file_id && (long)gid.targetPrefabId == c.prefab_instance;
        }

        // Reserialize has Unity rewrite the file and reports the lines that
        // changed (at most 20), comparing line by line.
        static JObject Reserialize(string file)
        {
            string full = CtxRun.Full(file);
            string[] before = File.ReadAllText(full).Split('\n');
            AssetDatabase.ForceReserializeAssets(new[] { file }, ForceReserializeAssetsOptions.ReserializeAssets);
            string[] after = File.ReadAllText(full).Split('\n');
            var diffs = new List<object>();
            int count = 0;
            int lines = Math.Max(before.Length, after.Length);
            for (int i = 0; i < lines; i++)
            {
                string a = i < before.Length ? before[i] : null;
                string b = i < after.Length ? after[i] : null;
                if (a == b)
                {
                    continue;
                }
                count++;
                if (diffs.Count < 20)
                {
                    diffs.Add(new JObject().Add("line", i + 1).Add("before", a).Add("after", b));
                }
            }
            return new JObject()
                .Add("changed", count > 0)
                .Add("changed_lines", count)
                .Add("lines_before", before.Length)
                .Add("lines_after", after.Length)
                .Add("diff", diffs);
        }
    }
}
