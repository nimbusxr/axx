// SPDX-License-Identifier: Apache-2.0
package us.nimbusxr.axx.idea.schema;

import com.intellij.openapi.application.ApplicationActivationListener;
import com.intellij.openapi.project.Project;
import com.intellij.openapi.project.ProjectManager;
import com.intellij.openapi.vfs.newvfs.BulkFileListener;
import com.intellij.openapi.vfs.newvfs.events.VFileEvent;
import com.intellij.openapi.wm.IdeFrame;

import org.jetbrains.annotations.NotNull;

import us.nimbusxr.axx.idea.AxxSettings;

import java.util.List;
import java.util.function.Consumer;

/**
 * Checks the open projects' schemas when they may have changed: when the IDE comes back to the
 * front (after an upgrade in a terminal, say), when an axx.yaml changes (the version it names),
 * when the project's packs change (axx-packs.yaml, its lock, axx-packs.local.yaml: axx.yaml's
 * schema has the packs' settings), and when the axx executable setting changes. {@link
 * AxxProjectSchemas} asks axx for every schema only when the axx or axx.yaml's schema changed.
 */
public final class AxxSchemaRefresher
        implements ApplicationActivationListener, BulkFileListener, AxxSettings.Listener {
    @Override
    public void applicationActivated(@NotNull IdeFrame ideFrame) {
        each(AxxProjectSchemas::refreshOnFront);
    }

    @Override
    public void after(@NotNull List<? extends VFileEvent> events) {
        boolean config = false;
        for (VFileEvent event : events) {
            String path = event.getPath();
            if (isPacksFile(path)) {
                each(AxxProjectSchemas::packsChanged);
                return;
            }
            config |= path.endsWith("/axx.yaml") || path.endsWith("/axx.yml");
        }
        if (config) {
            each(AxxProjectSchemas::refresh);
        }
    }

    /** Whether a file lists or pins the project's packs. */
    static boolean isPacksFile(@NotNull String path) {
        return path.endsWith("/axx-packs.yaml")
                || path.endsWith("/axx-packs.local.yaml")
                || path.endsWith("/axx-packs.lock");
    }

    @Override
    public void executableChanged() {
        each(AxxProjectSchemas::refresh);
    }

    private static void each(Consumer<AxxProjectSchemas> action) {
        for (Project project : ProjectManager.getInstance().getOpenProjects()) {
            if (!project.isDisposed() && !project.isDefault()) {
                action.accept(AxxProjectSchemas.getInstance(project));
            }
        }
    }
}
