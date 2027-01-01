package android.app;
public class Notification {
    public static final String CATEGORY_MESSAGE = "msg";
    public String titulo, corpo;
    public static class BigTextStyle { public BigTextStyle bigText(String s) { return this; } }
    public static class Builder {
        final Notification n = new Notification();
        public Builder(android.content.Context c, String canal) { }
        public Builder setSmallIcon(int i) { return this; }
        public Builder setColor(int i) { return this; }
        public Builder setContentTitle(String s) { n.titulo = s; return this; }
        public Builder setContentText(String s) { n.corpo = s; return this; }
        public Builder setStyle(BigTextStyle s) { return this; }
        public Builder setContentIntent(PendingIntent p) { return this; }
        public Builder setAutoCancel(boolean b) { return this; }
        public Builder setCategory(String s) { return this; }
        public Builder setOngoing(boolean b) { return this; }
        public Builder setShowWhen(boolean b) { return this; }
        public Notification build() { return n; }
    }
}
