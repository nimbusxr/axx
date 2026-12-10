// SPDX-License-Identifier: Apache-2.0
package us.nimbusxr.axx.idea;

import com.intellij.openapi.application.ApplicationManager;
import com.intellij.openapi.components.PersistentStateComponent;
import com.intellij.openapi.components.RoamingType;
import com.intellij.openapi.components.Service;
import com.intellij.openapi.components.State;
import com.intellij.openapi.components.Storage;
import com.intellij.util.messages.Topic;

import org.jetbrains.annotations.NotNull;
import org.jetbrains.annotations.Nullable;

/**
 * The plugin's settings (<em>Settings | Tools | axx</em>). The executable path depends on the
 * machine, so the settings do not roam.
 */
@Service(Service.Level.APP)
@State(
        name = "us.nimbusxr.axx.idea.AxxSettings",
        storages = @Storage(value = "axx.xml", roamingType = RoamingType.DISABLED))
public final class AxxSettings implements PersistentStateComponent<AxxSettings.StoredState> {

    /** The persisted form of the settings. */
    public static final class StoredState {
        /** The axx command on PATH, or a path to the binary (see {@link AxxExecutable}). */
        public String executable = AxxExecutable.DEFAULT;

        /** How long runs that watch the browsers wait after every browser action; 0 for none. */
        public int watchSlowdownMillis = DEFAULT_WATCH_SLOWDOWN_MILLIS;

        /** Whether the axx host starts when an axx project opens. */
        public boolean startHost;

        /** Whether the Run tool window comes forward when the axx host starts a run. */
        public boolean showHostRuns = true;

        /** Whether the axx host the IDE starts is in auto-mode ({@code axx host --auto}). */
        public boolean autoHost;
    }

    /** The default wait after every browser action when watching. */
    public static final int DEFAULT_WATCH_SLOWDOWN_MILLIS = 300;

    /** Hears about changed settings, on the application message bus. */
    public interface Listener {
        @Topic.AppLevel
        Topic<Listener> TOPIC = new Topic<>(Listener.class, Topic.BroadcastDirection.NONE);

        /** The axx executable setting changed. */
        void executableChanged();
    }

    private StoredState state = new StoredState();

    public static @NotNull AxxSettings getInstance() {
        return ApplicationManager.getApplication().getService(AxxSettings.class);
    }

    @Override
    public @NotNull StoredState getState() {
        return state;
    }

    @Override
    public void loadState(@NotNull StoredState state) {
        this.state = state;
    }

    /** The configured axx command or path; {@code axx} unless set. */
    public @NotNull String getExecutable() {
        return AxxExecutable.normalize(state.executable);
    }

    public void setExecutable(@Nullable String executable) {
        state.executable = AxxExecutable.normalize(executable);
    }

    /** How long runs that watch the browsers wait after every browser action; 0 for none. */
    public int getWatchSlowdownMillis() {
        return Math.max(0, state.watchSlowdownMillis);
    }

    public void setWatchSlowdownMillis(int millis) {
        state.watchSlowdownMillis = Math.max(0, millis);
    }

    /**
     * Whether the axx host ({@code axx host}) starts when an axx project opens, for the runs that
     * cannot start the project's services; off unless set.
     */
    public boolean isStartHost() {
        return state.startHost;
    }

    public void setStartHost(boolean startHost) {
        state.startHost = startHost;
    }

    /**
     * Whether the Run tool window comes forward when the axx host starts a run the IDE did not,
     * like an agent's; on unless set. Off, the run's tab is there all the same, in the back: the
     * window that has the person's attention keeps it.
     */
    public boolean isShowHostRuns() {
        return state.showHostRuns;
    }

    public void setShowHostRuns(boolean showHostRuns) {
        state.showHostRuns = showHostRuns;
    }

    /**
     * Whether the axx host the IDE starts is in auto-mode: it approves by itself a change that
     * cannot reach this machine past what the person approved, says so, and asks about the rest;
     * off unless set. An application setting, which a project's files cannot set.
     */
    public boolean isAutoHost() {
        return state.autoHost;
    }

    public void setAutoHost(boolean autoHost) {
        state.autoHost = autoHost;
    }
}
