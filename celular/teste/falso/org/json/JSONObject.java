package org.json;
import java.util.regex.*;
/** Só o bastante para os recados do painel. */
public class JSONObject {
    final String s;
    public JSONObject(String s) throws JSONException { this.s = s; }
    public JSONObject optJSONObject(String k) { int i = s.indexOf("\"" + k + "\":{"); try { return i < 0 ? null : new JSONObject(s.substring(i + k.length() + 3)); } catch (JSONException e) { return null; } }
    public long getLong(String k) throws JSONException { Matcher m = Pattern.compile("\"" + k + "\":(\\d+)").matcher(s); if (!m.find()) throw new JSONException(); return Long.parseLong(m.group(1)); }
    public String optString(String k) { return optString(k, ""); }
    public String optString(String k, String p) { Matcher m = Pattern.compile("\"" + k + "\":\"([^\"]*)\"").matcher(s); return m.find() ? m.group(1) : p; }
}
