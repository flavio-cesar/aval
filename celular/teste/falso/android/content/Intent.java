package android.content;
public class Intent {
    public static final int FLAG_ACTIVITY_NEW_TASK = 1;
    public Intent(Context c, Class<?> k) { }
    public Intent putExtra(String k, String v) { return this; }
    public Intent addFlags(int f) { return this; }
}
