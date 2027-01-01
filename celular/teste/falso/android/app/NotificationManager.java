package android.app;
public class NotificationManager {
    public static final int IMPORTANCE_MIN = 1, IMPORTANCE_HIGH = 4;
    public static final java.util.List<String> AVISOS = new java.util.concurrent.CopyOnWriteArrayList<>();
    public void createNotificationChannel(NotificationChannel c) { }
    public void notify(int id, Notification n) { }
    public void notify(String t, int id, Notification n) { AVISOS.add(n.titulo + ": " + n.corpo); }
}
