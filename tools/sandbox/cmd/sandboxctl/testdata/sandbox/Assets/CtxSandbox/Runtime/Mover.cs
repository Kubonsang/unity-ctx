using System.Collections.Generic;
using UnityEngine;

namespace CtxSandbox
{
    public enum MoveMode
    {
        Walk = 0,
        Run = 1,
        Fly = 5,
    }

    // Mover carries one field of each kind the sandbox checks: scalars, an
    // enum, a vector, lists, and references within and across files.
    public class Mover : MonoBehaviour
    {
        public float speed = 2.5f;
        public int hp = 100;
        public bool canJump = true;
        public string label = "mover";
        [TextArea] public string notes = "";
        public MoveMode mode = MoveMode.Walk;
        public Vector3 offset = Vector3.zero;
        public List<int> waypoints = new List<int>();
        public List<string> labels = new List<string>();
        public Transform target;
        public SandboxConfig config;
        public Material material;
        public GameObject spawnPrefab;
    }
}
