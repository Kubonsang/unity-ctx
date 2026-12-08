using System;
using System.Collections.Generic;
using System.IO;
using System.Text;
using UnityEditor;
using UnityEngine;

namespace CtxSandbox.EditorTools
{
    // CtxRun is the plumbing shared by the batch-mode entry points: command
    // line arguments, the step report every entry point writes to
    // GroundTruth/_run/<step>.json, and the exit code.
    //
    // A report carries the run id that tools/sandbox/run.ps1 passes with
    // -ctxRunId: the script trusts a step only when it finds a report with
    // its own run id, never Unity's exit code alone.
    //
    // Nothing written may hold an absolute path: reports are committed.
    public sealed class CtxRun
    {
        public const string GroundTruthDir = "GroundTruth";

        readonly string step;
        readonly string runId;
        readonly List<object> items = new List<object>();
        readonly List<object> errors = new List<object>();

        CtxRun(string step)
        {
            this.step = step;
            runId = Arg("-ctxRunId") ?? "";
        }

        public static CtxRun Begin(string step)
        {
            return new CtxRun(step);
        }

        public string RunId
        {
            get { return runId; }
        }

        public bool Failed
        {
            get { return errors.Count > 0; }
        }

        // Item records one unit of work: status is CREATED, EXISTS, OK,
        // SKIPPED or FAILED, detail says why when it is not obvious.
        public void Item(string name, string status, string detail)
        {
            var item = new JObject().Add("name", name).Add("status", status);
            if (!string.IsNullOrEmpty(detail))
            {
                item.Add("detail", Sanitize(detail));
            }
            items.Add(item);
            if (status == "FAILED")
            {
                errors.Add(new JObject().Add("name", name).Add("message", Sanitize(detail ?? "")));
            }
        }

        // Run runs one unit of work and records what it returned, or the
        // exception it threw, without stopping the others.
        public void Run(string name, Func<string> work)
        {
            try
            {
                string result = work() ?? "OK";
                string status = result;
                string detail = null;
                int space = result.IndexOf(' ');
                if (space > 0)
                {
                    status = result.Substring(0, space);
                    detail = result.Substring(space + 1);
                }
                Item(name, status, detail);
            }
            catch (Exception e)
            {
                Item(name, "FAILED", e.GetType().Name + ": " + e.Message);
            }
        }

        public void Error(string name, Exception e)
        {
            errors.Add(new JObject().Add("name", name).Add("message", Sanitize(e.GetType().Name + ": " + e.Message)));
        }

        // Finish writes the step report and exits Unity: 0 when every unit
        // succeeded or was skipped, 1 when any failed.
        public void Finish(JObject extra)
        {
            int code = Failed ? 1 : 0;
            var report = new JObject()
                .Add("step", step)
                .Add("run_id", runId)
                .Add("status", Failed ? "FAIL" : "OK")
                .Add("unity_version", Application.unityVersion)
                .Add("items", items)
                .Add("errors", errors);
            if (extra != null)
            {
                report.Add("summary", extra);
            }
            WriteJson(GroundTruthDir + "/_run/" + step + ".json", report);
            EditorApplication.Exit(code);
        }

        public static string Arg(string name)
        {
            string[] args = Environment.GetCommandLineArgs();
            for (int i = 0; i + 1 < args.Length; i++)
            {
                if (args[i] == name)
                {
                    return args[i + 1];
                }
            }
            return null;
        }

        public static bool Flag(string name)
        {
            return Array.IndexOf(Environment.GetCommandLineArgs(), name) >= 0;
        }

        // ProjectRoot is the sandbox folder (the parent of Assets). Use it to
        // reach files; never write it out.
        public static string ProjectRoot
        {
            get { return Path.GetDirectoryName(Application.dataPath); }
        }

        public static string Full(string projectRelative)
        {
            return Path.Combine(ProjectRoot, projectRelative.Replace('/', Path.DirectorySeparatorChar));
        }

        public static void WriteJson(string projectRelative, object value)
        {
            string file = Full(projectRelative);
            Directory.CreateDirectory(Path.GetDirectoryName(file));
            File.WriteAllText(file, CtxJson.Serialize(value), new UTF8Encoding(false));
        }

        // Sanitize removes the machine-specific parts a message can carry:
        // the project's absolute path (either slash) and the user's name.
        public static string Sanitize(string text)
        {
            if (string.IsNullOrEmpty(text))
            {
                return text;
            }
            string root = ProjectRoot;
            text = text.Replace(root, "<project>").Replace(root.Replace('\\', '/'), "<project>");
            string home = Environment.GetFolderPath(Environment.SpecialFolder.UserProfile);
            if (!string.IsNullOrEmpty(home))
            {
                text = text.Replace(home, "<home>").Replace(home.Replace('\\', '/'), "<home>");
            }
            string user = Environment.UserName;
            if (!string.IsNullOrEmpty(user) && user.Length > 2)
            {
                text = text.Replace(user, "<user>");
            }
            return text;
        }
    }
}
