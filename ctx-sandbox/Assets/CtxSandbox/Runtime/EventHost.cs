using UnityEngine;
using UnityEngine.Events;

namespace CtxSandbox
{
    // EventHost holds UnityEvents whose persistent listeners call its own
    // methods, one per argument mode.
    public class EventHost : MonoBehaviour
    {
        public UnityEvent onFire = new UnityEvent();
        public UnityEvent<int> onScore = new UnityEvent<int>();

        public void OnVoid() { }
        public void OnInt(int value) { }
        public void OnFloat(float value) { }
        public void OnBool(bool value) { }
        public void OnString(string value) { }
        public void OnObject(GameObject value) { }
    }
}
