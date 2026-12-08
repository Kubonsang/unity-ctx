using System;
using System.Collections.Generic;
using System.IO;
using UnityEditor;
using UnityEditor.Events;
using UnityEditor.SceneManagement;
using UnityEngine;
using UnityEngine.Events;
using UnityEngine.SceneManagement;
using Object = UnityEngine.Object;

namespace CtxSandbox.EditorTools
{
    // Generate builds the sandbox's Core assets under Assets/Generated in
    // batch mode:
    //
    //   Unity -batchmode -nographics -quit -projectPath ctx-sandbox
    //         -executeMethod CtxSandbox.EditorTools.Generate.Run -ctxRunId <id>
    //
    // It only creates what is missing, so re-running keeps every GUID. Pass
    // -ctxRegenerate to delete Assets/Generated and build it again (new GUIDs).
    // Each unit reports CREATED, EXISTS, SKIPPED or FAILED in
    // GroundTruth/_run/generate.json.
    public static class Generate
    {
        public const string Root = "Assets/Generated";
        public const string ConfigAPath = Root + "/Data/ConfigA.asset";
        public const string ConfigBPath = Root + "/Data/ConfigB.asset";
        public const string MaterialPath = Root + "/Materials/Red.mat";
        public const string BasicPath = Root + "/Prefabs/Basic.prefab";
        public const string VariantPath = Root + "/Prefabs/Basic Variant.prefab";
        public const string NestedPath = Root + "/Prefabs/Nested.prefab";
        public const string MainScenePath = Root + "/Scenes/Main.unity";
        public const string EmptyScenePath = Root + "/Scenes/Empty.unity";

        public const string Tag = "CtxTag";
        public const int Layer = 8;
        public const string LayerName = "CtxLayer";

        public static void Run()
        {
            var run = CtxRun.Begin("generate");
            try
            {
                if (CtxRun.Flag("-ctxRegenerate") && AssetDatabase.IsValidFolder(Root))
                {
                    AssetDatabase.DeleteAsset(Root);
                }
                foreach (string folder in new[] { "Data", "Materials", "Prefabs", "Scenes" })
                {
                    EnsureFolder(Root + "/" + folder);
                }
                run.Run("tags_and_layers", EnsureTagsAndLayers);
                run.Run("config_b", CreateConfigB);
                run.Run("config_a", CreateConfigA);
                run.Run("material", CreateMaterial);
                run.Run("basic_prefab", CreateBasic);
                run.Run("config_a_prefab_link", LinkConfigToPrefab);
                run.Run("variant_prefab", CreateVariant);
                run.Run("nested_prefab", CreateNested);
                run.Run("main_scene", CreateMainScene);
                run.Run("empty_scene", CreateEmptyScene);
                run.Run("build_scenes", SetBuildScenes);
                AssetDatabase.SaveAssets();
            }
            catch (Exception e)
            {
                run.Error("generate", e);
            }
            run.Finish(null);
        }

        static void EnsureFolder(string path)
        {
            if (AssetDatabase.IsValidFolder(path))
            {
                return;
            }
            int slash = path.LastIndexOf('/');
            string parent = path.Substring(0, slash);
            EnsureFolder(parent);
            AssetDatabase.CreateFolder(parent, path.Substring(slash + 1));
        }

        static T Load<T>(string path) where T : Object
        {
            return AssetDatabase.LoadAssetAtPath<T>(path);
        }

        static bool Exists(string path)
        {
            return File.Exists(CtxRun.Full(path));
        }

        static string EnsureTagsAndLayers()
        {
            Object[] assets = AssetDatabase.LoadAllAssetsAtPath("ProjectSettings/TagManager.asset");
            if (assets == null || assets.Length == 0)
            {
                return "SKIPPED no TagManager.asset";
            }
            var manager = new SerializedObject(assets[0]);
            bool changed = false;

            SerializedProperty tags = manager.FindProperty("tags");
            bool hasTag = false;
            for (int i = 0; i < tags.arraySize; i++)
            {
                if (tags.GetArrayElementAtIndex(i).stringValue == Tag)
                {
                    hasTag = true;
                }
            }
            if (!hasTag)
            {
                tags.InsertArrayElementAtIndex(tags.arraySize);
                tags.GetArrayElementAtIndex(tags.arraySize - 1).stringValue = Tag;
                changed = true;
            }

            SerializedProperty layer = manager.FindProperty("layers").GetArrayElementAtIndex(Layer);
            if (layer.stringValue != LayerName)
            {
                if (!string.IsNullOrEmpty(layer.stringValue))
                {
                    return "FAILED layer " + Layer + " is already named " + layer.stringValue;
                }
                layer.stringValue = LayerName;
                changed = true;
            }

            if (changed)
            {
                manager.ApplyModifiedPropertiesWithoutUndo();
                AssetDatabase.SaveAssets();
                return "CREATED";
            }
            return "EXISTS";
        }

        static string CreateConfigB()
        {
            if (Exists(ConfigBPath))
            {
                return "EXISTS";
            }
            var b = ScriptableObject.CreateInstance<SandboxConfig>();
            b.level = 2;
            b.title = "Config B";
            AssetDatabase.CreateAsset(b, ConfigBPath);
            return "CREATED";
        }

        static string CreateConfigA()
        {
            if (Exists(ConfigAPath))
            {
                return "EXISTS";
            }
            var b = Load<SandboxConfig>(ConfigBPath);
            var a = ScriptableObject.CreateInstance<SandboxConfig>();
            a.level = 7;
            a.gravity = -3.5f;
            a.title = "Config A";
            a.description = "first line\nsecond line\n  indented third";
            a.names = new List<string> { "alpha", "beta", "gamma" };
            a.next = b;
            a.chain = new List<SandboxConfig> { b, null, b };
            a.shapes = new List<IShape> { new Circle { radius = 2f }, new Square { side = 3f, name = "box" }, null };
            AssetDatabase.CreateAsset(a, ConfigAPath);
            return "CREATED";
        }

        static string CreateMaterial()
        {
            if (Exists(MaterialPath))
            {
                return "EXISTS";
            }
            Shader shader = Shader.Find("Standard");
            if (shader == null)
            {
                shader = Shader.Find("Universal Render Pipeline/Lit");
            }
            if (shader == null)
            {
                return "SKIPPED no Standard or URP Lit shader";
            }
            var material = new Material(shader) { color = Color.red };
            AssetDatabase.CreateAsset(material, MaterialPath);
            return "CREATED";
        }

        // Basic: a script with every field kind, a three-level hierarchy
        // (Basic/Body/Muzzle), built-in mesh and material references, a
        // reference within the file (target) and across files (config,
        // material).
        static string CreateBasic()
        {
            if (Exists(BasicPath))
            {
                return "EXISTS";
            }
            var root = new GameObject("Basic");
            var mover = root.AddComponent<CtxSandbox.Mover>();
            root.AddComponent<PlainTag>();
            GameObject body = GameObject.CreatePrimitive(PrimitiveType.Cube);
            body.name = "Body";
            body.transform.SetParent(root.transform, false);
            var muzzle = new GameObject("Muzzle");
            muzzle.transform.SetParent(body.transform, false);
            muzzle.transform.localPosition = new Vector3(0f, 0.5f, 1f);

            var material = Load<Material>(MaterialPath);
            if (material != null)
            {
                body.GetComponent<MeshRenderer>().sharedMaterial = material;
            }
            mover.speed = 3.25f;
            mover.hp = 120;
            mover.label = "basic";
            mover.notes = "line one\nline two";
            mover.mode = MoveMode.Run;
            mover.offset = new Vector3(1f, 2f, 3f);
            mover.waypoints = new List<int> { 1, 2, 3 };
            // Strings that read like other types: whether Unity quotes them
            // decides whether a YAML reader sees a string, an int, a float or
            // a bool.
            mover.labels = new List<string> { "x", "007", "1.50", "true", "" };
            mover.target = muzzle.transform;
            mover.config = Load<SandboxConfig>(ConfigAPath);
            mover.material = material;

            bool ok;
            PrefabUtility.SaveAsPrefabAsset(root, BasicPath, out ok);
            Object.DestroyImmediate(root);
            return ok ? "CREATED" : "FAILED SaveAsPrefabAsset returned false";
        }

        // ConfigA.prefab points at Basic, which points back at ConfigA: set
        // once both exist.
        static string LinkConfigToPrefab()
        {
            var a = Load<SandboxConfig>(ConfigAPath);
            var basic = Load<GameObject>(BasicPath);
            if (a == null || basic == null)
            {
                return "SKIPPED ConfigA or Basic missing";
            }
            if (a.prefab == basic)
            {
                return "EXISTS";
            }
            a.prefab = basic;
            EditorUtility.SetDirty(a);
            AssetDatabase.SaveAssets();
            return "CREATED";
        }

        // Basic Variant overrides a scalar, a list (size and element) and an
        // object reference, adds a component and a child, and removes a
        // component.
        static string CreateVariant()
        {
            if (Exists(VariantPath))
            {
                return "EXISTS";
            }
            var basic = Load<GameObject>(BasicPath);
            if (basic == null)
            {
                return "FAILED Basic.prefab missing";
            }
            var instance = (GameObject)PrefabUtility.InstantiatePrefab(basic);
            var mover = instance.GetComponent<CtxSandbox.Mover>();
            mover.speed = 9.5f;
            mover.waypoints = new List<int> { 1, 20 };
            mover.config = Load<SandboxConfig>(ConfigBPath);
            PrefabUtility.RecordPrefabInstancePropertyModifications(mover);
            instance.AddComponent<Rigidbody>();
            var extra = new GameObject("Extra");
            extra.transform.SetParent(instance.transform, false);

            string removed;
            Transform body = instance.transform.Find("Body");
            try
            {
                Object.DestroyImmediate(body.GetComponent<BoxCollider>());
                removed = body.GetComponent<BoxCollider>() == null ? "removed BoxCollider" : "BoxCollider not removed";
            }
            catch (Exception e)
            {
                removed = "BoxCollider removal skipped: " + e.GetType().Name;
            }

            bool ok;
            PrefabUtility.SaveAsPrefabAsset(instance, VariantPath, out ok);
            Object.DestroyImmediate(instance);
            return ok ? "CREATED " + removed : "FAILED SaveAsPrefabAsset returned false";
        }

        // Nested holds one Basic instance (renamed, with overrides on its root
        // script and on an inner object, and a component added to an inner
        // object, which needs a stripped block) and a plain child.
        static string CreateNested()
        {
            if (Exists(NestedPath))
            {
                return "EXISTS";
            }
            var basic = Load<GameObject>(BasicPath);
            if (basic == null)
            {
                return "FAILED Basic.prefab missing";
            }
            var root = new GameObject("Nested");
            var inner = (GameObject)PrefabUtility.InstantiatePrefab(basic, root.transform);
            inner.name = "InnerBasic";
            PrefabUtility.RecordPrefabInstancePropertyModifications(inner);
            var mover = inner.GetComponent<CtxSandbox.Mover>();
            mover.speed = 7f;
            PrefabUtility.RecordPrefabInstancePropertyModifications(mover);
            Transform muzzle = inner.transform.Find("Body/Muzzle");
            muzzle.localPosition = new Vector3(0f, 1f, 2f);
            PrefabUtility.RecordPrefabInstancePropertyModifications(muzzle);
            muzzle.gameObject.AddComponent<PlainTag>();

            var plain = new GameObject("Plain");
            plain.transform.SetParent(root.transform, false);
            plain.AddComponent<CtxSandbox.Other.Mover>();

            bool ok;
            PrefabUtility.SaveAsPrefabAsset(root, NestedPath, out ok);
            Object.DestroyImmediate(root);
            return ok ? "CREATED" : "FAILED SaveAsPrefabAsset returned false";
        }

        static GameObject Child(GameObject parent, string name)
        {
            var go = new GameObject(name);
            go.transform.SetParent(parent.transform, false);
            return go;
        }

        static GameObject InstantiateUnder(string prefabPath, GameObject parent, string name)
        {
            var prefab = Load<GameObject>(prefabPath);
            if (prefab == null)
            {
                return null;
            }
            var instance = (GameObject)PrefabUtility.InstantiatePrefab(prefab);
            instance.transform.SetParent(parent.transform, false);
            if (name != null)
            {
                instance.name = name;
                PrefabUtility.RecordPrefabInstancePropertyModifications(instance);
            }
            return instance;
        }

        // Main: a four-level hierarchy, an inactive object, a custom tag and
        // layer, two siblings with one name, two scripts of one class name on
        // one object, UnityEvents in every argument mode and call state, and
        // prefab instances with and without overrides.
        static string CreateMainScene()
        {
            if (Exists(MainScenePath))
            {
                return "EXISTS";
            }
            Scene scene = EditorSceneManager.NewScene(NewSceneSetup.EmptyScene, NewSceneMode.Single);
            var notes = new List<string>();

            var camera = new GameObject("Main Camera");
            camera.AddComponent<Camera>();
            camera.tag = "MainCamera";
            var sun = new GameObject("Sun");
            sun.AddComponent<Light>().type = LightType.Directional;

            var world = new GameObject("World");
            GameObject level = Child(world, "Level");
            GameObject room = Child(level, "Room");
            GameObject lamp = Child(room, "Lamp");
            lamp.tag = Tag;
            lamp.layer = Layer;
            Child(world, "Spawn");
            Child(world, "Spawn").transform.localPosition = new Vector3(5f, 0f, 0f);
            Child(world, "Hidden").SetActive(false);

            GameObject walker = Child(world, "Walker");
            var walkerMover = walker.AddComponent<CtxSandbox.Mover>();
            walkerMover.speed = 1.5f;
            walkerMover.target = lamp.transform;
            walkerMover.config = Load<SandboxConfig>(ConfigAPath);
            walkerMover.spawnPrefab = Load<GameObject>(BasicPath);
            walker.AddComponent<CtxSandbox.Other.Mover>();

            var host = Child(world, "EventHost").AddComponent<EventHost>();
            UnityEventTools.AddVoidPersistentListener(host.onFire, host.OnVoid);
            UnityEventTools.AddIntPersistentListener(host.onFire, host.OnInt, 5);
            UnityEventTools.AddFloatPersistentListener(host.onFire, host.OnFloat, 0.25f);
            UnityEventTools.AddBoolPersistentListener(host.onFire, host.OnBool, true);
            UnityEventTools.AddStringPersistentListener(host.onFire, host.OnString, "hello");
            UnityEventTools.AddObjectPersistentListener<GameObject>(host.onFire, host.OnObject, lamp);
            UnityEventTools.AddPersistentListener(host.onFire);
            host.onFire.SetPersistentListenerState(0, UnityEventCallState.Off);
            host.onFire.SetPersistentListenerState(1, UnityEventCallState.EditorAndRuntime);
            UnityEventTools.AddPersistentListener(host.onScore, host.OnInt);

            GameObject overridden = InstantiateUnder(BasicPath, world, "Basic Overridden");
            if (overridden != null)
            {
                var mover = overridden.GetComponent<CtxSandbox.Mover>();
                mover.speed = 11f;
                mover.hp = 5;
                mover.target = lamp.transform;
                mover.config = Load<SandboxConfig>(ConfigBPath);
                mover.waypoints = new List<int> { 4, 5, 6, 7 };
                PrefabUtility.RecordPrefabInstancePropertyModifications(mover);
            }
            else
            {
                notes.Add("no Basic instance");
            }
            if (InstantiateUnder(BasicPath, world, null) == null)
            {
                notes.Add("no plain Basic instance");
            }
            if (InstantiateUnder(VariantPath, world, null) == null)
            {
                notes.Add("no Variant instance");
            }
            GameObject nested = InstantiateUnder(NestedPath, world, null);
            if (nested != null)
            {
                var innerMover = nested.transform.Find("InnerBasic").GetComponent<CtxSandbox.Mover>();
                innerMover.speed = 13f;
                PrefabUtility.RecordPrefabInstancePropertyModifications(innerMover);
            }
            else
            {
                notes.Add("no Nested instance");
            }

            if (!EditorSceneManager.SaveScene(scene, MainScenePath))
            {
                return "FAILED SaveScene returned false";
            }
            return notes.Count == 0 ? "CREATED" : "CREATED " + string.Join("; ", notes);
        }

        static string CreateEmptyScene()
        {
            if (Exists(EmptyScenePath))
            {
                return "EXISTS";
            }
            Scene scene = EditorSceneManager.NewScene(NewSceneSetup.EmptyScene, NewSceneMode.Single);
            return EditorSceneManager.SaveScene(scene, EmptyScenePath) ? "CREATED" : "FAILED SaveScene returned false";
        }

        // Build list: Main enabled, Empty disabled.
        static string SetBuildScenes()
        {
            EditorBuildSettings.scenes = new[]
            {
                new EditorBuildSettingsScene(MainScenePath, true),
                new EditorBuildSettingsScene(EmptyScenePath, false),
            };
            return "OK";
        }
    }
}
