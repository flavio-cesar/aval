package android.app;
import android.content.Context;
public abstract class Service extends Context {
    public static final int START_STICKY = 1, START_NOT_STICKY = 2;
    public void onCreate() { }
    public void onDestroy() { }
    public int onStartCommand(android.content.Intent i, int f, int id) { return 0; }
    public abstract android.os.IBinder onBind(android.content.Intent i);
    public void startForeground(int id, Notification n) { }
    public void startForeground(int id, Notification n, int t) { }
    public void stopSelf() { }
}
