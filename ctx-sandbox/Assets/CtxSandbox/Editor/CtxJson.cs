using System;
using System.Collections;
using System.Collections.Generic;
using System.Globalization;
using System.Text;

namespace CtxSandbox.EditorTools
{
    // JObject is a JSON object that keeps keys in the order they are added, so
    // the same data always serializes to the same bytes.
    public sealed class JObject
    {
        internal readonly List<KeyValuePair<string, object>> Fields = new List<KeyValuePair<string, object>>();

        public JObject Add(string key, object value)
        {
            Fields.Add(new KeyValuePair<string, object>(key, value));
            return this;
        }
    }

    // CtxJson writes JObject trees: two-space indent, "\n" line ends,
    // invariant-culture numbers. Values may be null, string, bool, integral
    // and floating numbers, JObject, or any IList.
    public static class CtxJson
    {
        public static string Serialize(object value)
        {
            var sb = new StringBuilder();
            Write(sb, value, 0);
            sb.Append('\n');
            return sb.ToString();
        }

        static void Write(StringBuilder sb, object value, int depth)
        {
            switch (value)
            {
                case null:
                    sb.Append("null");
                    return;
                case string s:
                    WriteString(sb, s);
                    return;
                case bool b:
                    sb.Append(b ? "true" : "false");
                    return;
                case int i:
                    sb.Append(i.ToString(CultureInfo.InvariantCulture));
                    return;
                case long l:
                    sb.Append(l.ToString(CultureInfo.InvariantCulture));
                    return;
                case ulong u:
                    sb.Append(u.ToString(CultureInfo.InvariantCulture));
                    return;
                case float f:
                    WriteFloat(sb, f.ToString("R", CultureInfo.InvariantCulture), float.IsNaN(f) || float.IsInfinity(f));
                    return;
                case double d:
                    WriteFloat(sb, d.ToString("R", CultureInfo.InvariantCulture), double.IsNaN(d) || double.IsInfinity(d));
                    return;
                case JObject obj:
                    WriteObject(sb, obj, depth);
                    return;
                case IList list:
                    WriteList(sb, list, depth);
                    return;
                default:
                    WriteString(sb, Convert.ToString(value, CultureInfo.InvariantCulture));
                    return;
            }
        }

        // A non-finite number has no JSON form: write it as a string.
        static void WriteFloat(StringBuilder sb, string text, bool nonFinite)
        {
            if (nonFinite)
            {
                WriteString(sb, text);
                return;
            }
            sb.Append(text);
        }

        static void WriteObject(StringBuilder sb, JObject obj, int depth)
        {
            if (obj.Fields.Count == 0)
            {
                sb.Append("{}");
                return;
            }
            sb.Append("{\n");
            for (int i = 0; i < obj.Fields.Count; i++)
            {
                Indent(sb, depth + 1);
                WriteString(sb, obj.Fields[i].Key);
                sb.Append(": ");
                Write(sb, obj.Fields[i].Value, depth + 1);
                sb.Append(i + 1 < obj.Fields.Count ? ",\n" : "\n");
            }
            Indent(sb, depth);
            sb.Append('}');
        }

        static void WriteList(StringBuilder sb, IList list, int depth)
        {
            if (list.Count == 0)
            {
                sb.Append("[]");
                return;
            }
            sb.Append("[\n");
            for (int i = 0; i < list.Count; i++)
            {
                Indent(sb, depth + 1);
                Write(sb, list[i], depth + 1);
                sb.Append(i + 1 < list.Count ? ",\n" : "\n");
            }
            Indent(sb, depth);
            sb.Append(']');
        }

        static void Indent(StringBuilder sb, int depth)
        {
            sb.Append(' ', depth * 2);
        }

        static void WriteString(StringBuilder sb, string s)
        {
            sb.Append('"');
            foreach (char c in s)
            {
                switch (c)
                {
                    case '"': sb.Append("\\\""); break;
                    case '\\': sb.Append("\\\\"); break;
                    case '\n': sb.Append("\\n"); break;
                    case '\r': sb.Append("\\r"); break;
                    case '\t': sb.Append("\\t"); break;
                    default:
                        if (c < 0x20)
                        {
                            sb.Append("\\u").Append(((int)c).ToString("x4", CultureInfo.InvariantCulture));
                        }
                        else
                        {
                            sb.Append(c);
                        }
                        break;
                }
            }
            sb.Append('"');
        }
    }
}
