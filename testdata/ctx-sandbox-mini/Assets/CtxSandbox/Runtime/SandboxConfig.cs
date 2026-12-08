using System;
using System.Collections.Generic;
using UnityEngine;

namespace CtxSandbox
{
    public interface IShape
    {
    }

    [Serializable]
    public class Circle : IShape
    {
        public float radius = 1f;
    }

    [Serializable]
    public class Square : IShape
    {
        public float side = 1f;
        public string name = "square";
    }

    // SandboxConfig is the sandbox's ScriptableObject: scalars, a multi-line
    // string, lists, references to other assets, and a [SerializeReference]
    // list of plain classes.
    public class SandboxConfig : ScriptableObject
    {
        public int level = 1;
        public float gravity = -9.81f;
        public string title = "config";
        [TextArea] public string description = "";
        public List<string> names = new List<string>();
        public SandboxConfig next;
        public List<SandboxConfig> chain = new List<SandboxConfig>();
        public GameObject prefab;
        [SerializeReference] public List<IShape> shapes = new List<IShape>();
    }
}
