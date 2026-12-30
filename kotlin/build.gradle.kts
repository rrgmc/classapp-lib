import org.jetbrains.kotlin.gradle.dsl.JvmTarget
import org.jetbrains.kotlin.gradle.dsl.KotlinJvmProjectExtension

plugins {
    alias(libs.plugins.kotlin.jvm) apply false
    alias(libs.plugins.kotlin.serialization) apply false
}

// What both libraries share. They are plain JVM libraries, so Android apps and
// other JVM programs can use them.
subprojects {
    apply(plugin = "org.jetbrains.kotlin.jvm")
    apply(plugin = "org.jetbrains.kotlin.plugin.serialization")
    apply(plugin = "java-library")
    apply(plugin = "maven-publish")

    // The group that JitPack gives to the modules of this repository.
    group = "com.github.rrgmc.classapp-lib"
    // The version is the release tag: -PlibVersion=<tag>. Never hand-edit it.
    version = (findProperty("libVersion") as String?) ?: "0.0.0-dev"

    extensions.configure<KotlinJvmProjectExtension> {
        explicitApi()
        compilerOptions {
            jvmTarget.set(JvmTarget.JVM_17)
            allWarningsAsErrors.set(true)
        }
    }
    extensions.configure<JavaPluginExtension> {
        sourceCompatibility = JavaVersion.VERSION_17
        targetCompatibility = JavaVersion.VERSION_17
        withSourcesJar()
    }
    tasks.withType<Jar>().configureEach {
        from(rootProject.layout.projectDirectory.file("../LICENSE")) { into("META-INF") }
    }
    tasks.withType<Test>().configureEach {
        // The shared test cases (see spec/README.md).
        val spec = rootProject.layout.projectDirectory.dir("../spec")
        inputs.dir(spec).withPathSensitivity(PathSensitivity.RELATIVE)
        systemProperty("classapp.spec", spec.asFile.canonicalPath)
        // -PtokenFile=<path> also runs the tests against the real server.
        (findProperty("tokenFile") as String?)?.let {
            systemProperty("classapp.tokenFile", rootProject.file(it).path)
            outputs.upToDateWhen { false }
        }
    }
    extensions.configure<PublishingExtension> {
        publications.create<MavenPublication>("maven") {
            from(components["java"])
            pom {
                name.set(project.name)
                url.set("https://github.com/rrgmc/classapp-lib")
                licenses {
                    license {
                        name.set("MIT")
                        url.set("https://opensource.org/license/mit")
                    }
                }
            }
        }
    }
}
