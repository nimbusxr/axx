// SPDX-License-Identifier: Apache-2.0
package us.nimbusxr.axx.idea;

import com.intellij.execution.configurations.GeneralCommandLine;
import com.intellij.openapi.application.ReadAction;
import com.intellij.openapi.project.Project;
import com.intellij.openapi.projectRoots.Sdk;
import com.intellij.openapi.roots.ProjectRootManager;

import org.jetbrains.annotations.NotNull;
import org.jetbrains.annotations.Nullable;

import java.io.File;
import java.nio.file.Files;
import java.nio.file.Path;
import java.util.Map;

/**
 * The project's JDK, as the IDE has it (<em>File | Project Structure | Project | SDK</em>), for
 * what the plugin starts: the axx host and runs. Without it they would have the Java of the
 * environment the IDE read from the person's shell as it launched, which is often another one: a
 * service that needs the project's Java 21 then starts on the IDE's 17.
 */
public final class ProjectJdk {
    /** The name of the IDE's Java SDK type (JavaSdk), which this platform plugin cannot import. */
    private static final String JAVA_SDK = "JavaSDK";

    private ProjectJdk() {}

    /** The home of the project's JDK, or null when the project has none. */
    public static @Nullable Path home(@NotNull Project project) {
        Sdk sdk =
                ReadAction.computeBlocking(
                        () ->
                                project.isDisposed()
                                        ? null
                                        : ProjectRootManager.getInstance(project).getProjectSdk());
        if (sdk == null || !JAVA_SDK.equals(sdk.getSdkType().getName()) || sdk.getHomePath() == null) {
            return null;
        }
        Path home = Path.of(sdk.getHomePath());
        return Files.isDirectory(home.resolve("bin")) ? home : null;
    }

    /**
     * Gives a command line the project's JDK, when the project has one: {@code JAVA_HOME} and its
     * {@code bin} first on {@code PATH}. A command line that sets {@code JAVA_HOME} itself keeps
     * it.
     *
     * @return the JDK's home, or null when nothing changed
     */
    public static @Nullable Path apply(@NotNull Project project, @NotNull GeneralCommandLine line) {
        Path home = home(project);
        if (home == null || line.getEnvironment().containsKey("JAVA_HOME")) {
            return null;
        }
        line.withEnvironment(environment(home, line.getEffectiveEnvironment()));
        return home;
    }

    /** What a JDK's home changes of an environment: JAVA_HOME, and PATH with its bin first. */
    static @NotNull Map<String, String> environment(
            @NotNull Path home, @NotNull Map<String, String> environment) {
        String path = environment.getOrDefault("PATH", "");
        String bin = home.resolve("bin").toString();
        return Map.of(
                "JAVA_HOME", home.toString(),
                "PATH", path.isEmpty() ? bin : bin + File.pathSeparator + path);
    }
}
