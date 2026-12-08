using UnityEngine;

namespace CtxSandbox.Other
{
    // Same class name as CtxSandbox.Mover, in another namespace and folder:
    // a name lookup must not pick one silently.
    public class Mover : MonoBehaviour
    {
        public float speed = 1f;
    }
}
