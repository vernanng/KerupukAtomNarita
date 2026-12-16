# Keep rules for Kerupuk Atom Narita Android release builds.

# kotlinx.serialization generated serializers & companion classes
-keepattributes *Annotation*, InnerClasses
-dontnote kotlinx.serialization.AnnotationsKt

-keepclassmembers class kotlinx.serialization.json.** {
    *** Companion;
}
-keepclasseswithmembers class kotlinx.serialization.json.** {
    kotlinx.serialization.KSerializer serializer(...);
}

-keep,includedescriptorclasses class com.narita.kerupukatom.model.**$$serializer { *; }
-keepclassmembers class com.narita.kerupukatom.model.** {
    *** Companion;
}
-keepclasseswithmembers class com.narita.kerupukatom.model.** {
    kotlinx.serialization.KSerializer serializer(...);
}

# OkHttp / Okio optional platform annotations
-dontwarn okhttp3.**
-dontwarn okio.**
-dontwarn javax.annotation.**
-dontwarn org.conscrypt.**
-dontwarn org.bouncycastle.**
-dontwarn org.openjsse.**
