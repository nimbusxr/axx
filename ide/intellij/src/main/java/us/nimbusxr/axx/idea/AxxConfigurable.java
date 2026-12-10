// SPDX-License-Identifier: Apache-2.0
package us.nimbusxr.axx.idea;

import com.intellij.openapi.application.ApplicationManager;
import com.intellij.openapi.fileChooser.FileChooserDescriptorFactory;
import com.intellij.openapi.options.Configurable;
import com.intellij.openapi.ui.TextFieldWithBrowseButton;
import com.intellij.ui.JBIntSpinner;
import com.intellij.ui.components.JBCheckBox;
import com.intellij.util.ui.FormBuilder;

import org.jetbrains.annotations.Nullable;

import java.awt.FlowLayout;

import javax.swing.JComponent;
import javax.swing.JLabel;
import javax.swing.JPanel;

/**
 * <em>Settings | Tools | axx</em>: where to find the axx executable, for the language server and
 * axx run configurations, how much runs that watch the browsers slow down, and whether the axx host
 * starts with an axx project.
 */
public final class AxxConfigurable implements Configurable {
    private static final int MAX_SLOWDOWN_MILLIS = 10_000;

    private @Nullable TextFieldWithBrowseButton executable;
    private @Nullable JBIntSpinner watchSlowdown;
    private @Nullable JBCheckBox startHost;
    private @Nullable JBCheckBox showHostRuns;
    private @Nullable JBCheckBox autoHost;

    @Override
    public String getDisplayName() {
        return "axx";
    }

    @Override
    public @Nullable JComponent createComponent() {
        executable = new TextFieldWithBrowseButton();
        executable.addBrowseFolderListener(
                null, FileChooserDescriptorFactory.singleFile().withTitle("axx Executable"));
        watchSlowdown =
                new JBIntSpinner(
                        AxxSettings.DEFAULT_WATCH_SLOWDOWN_MILLIS, 0, MAX_SLOWDOWN_MILLIS, 50);
        JPanel slowdown = new JPanel(new FlowLayout(FlowLayout.LEFT, 0, 0));
        slowdown.add(watchSlowdown);
        slowdown.add(new JLabel(" ms"));
        startHost = new JBCheckBox("Start the axx host when an axx project opens");
        showHostRuns =
                new JBCheckBox("Bring the Run window forward when the axx host starts a run");
        autoHost =
                new JBCheckBox(
                        "Auto-mode: the axx host approves changes that cannot reach this machine");
        return FormBuilder.createFormBuilder()
                .addLabeledComponent("axx executable:", executable)
                .addTooltip(
                        "The axx command, found on PATH or where axx's installers put it, or the"
                                + " path to the axx binary. A relative path starts at the project"
                                + " directory.")
                .addLabeledComponent("Slowdown when watching the browsers:", slowdown)
                .addTooltip(
                        "Runs that watch the browsers wait this long after every browser action,"
                                + " so you can follow what happens. 0 adds no wait.")
                .addComponent(startHost)
                .addTooltip(
                        "axx host starts the project's services for the runs that cannot, like an"
                                + " agent's in a sandbox without Docker, and asks you here before"
                                + " it starts services whose definition changed. Tools | Start axx"
                                + " Host starts it too.")
                .addComponent(showHostRuns)
                .addTooltip(
                        "The runs the axx host serves, like an agent's, get a tab in the Run"
                                + " window either way. Off, the window you are in stays in front."
                                + " Runs you start from the IDE always come forward.")
                .addComponent(autoHost)
                .addTooltip(
                        "The host approves by itself what runs in containers, unless it brings a"
                                + " new warning, and a built file a service runs built again. It"
                                + " still asks about commands, environments and scripts that run"
                                + " on this machine, apps, and restarts, and tells you each change"
                                + " it approved. Takes effect when the host starts again.")
                .addComponentFillVertically(new JPanel(), 0)
                .getPanel();
    }

    @Override
    public boolean isModified() {
        AxxSettings settings = AxxSettings.getInstance();
        return (executable != null
                        && !AxxExecutable.normalize(executable.getText())
                                .equals(settings.getExecutable()))
                || (watchSlowdown != null
                        && watchSlowdown.getNumber() != settings.getWatchSlowdownMillis())
                || (startHost != null && startHost.isSelected() != settings.isStartHost())
                || (showHostRuns != null
                        && showHostRuns.isSelected() != settings.isShowHostRuns())
                || (autoHost != null && autoHost.isSelected() != settings.isAutoHost());
    }

    @Override
    public void apply() {
        AxxSettings settings = AxxSettings.getInstance();
        if (watchSlowdown != null) {
            settings.setWatchSlowdownMillis(watchSlowdown.getNumber());
        }
        if (startHost != null) {
            settings.setStartHost(startHost.isSelected());
        }
        if (showHostRuns != null) {
            settings.setShowHostRuns(showHostRuns.isSelected());
        }
        if (autoHost != null) {
            settings.setAutoHost(autoHost.isSelected());
        }
        if (executable == null
                || AxxExecutable.normalize(executable.getText()).equals(settings.getExecutable())) {
            return;
        }
        settings.setExecutable(executable.getText());
        ApplicationManager.getApplication()
                .getMessageBus()
                .syncPublisher(AxxSettings.Listener.TOPIC)
                .executableChanged();
    }

    @Override
    public void reset() {
        if (executable != null) {
            executable.setText(AxxSettings.getInstance().getExecutable());
        }
        if (watchSlowdown != null) {
            watchSlowdown.setNumber(AxxSettings.getInstance().getWatchSlowdownMillis());
        }
        if (startHost != null) {
            startHost.setSelected(AxxSettings.getInstance().isStartHost());
        }
        if (showHostRuns != null) {
            showHostRuns.setSelected(AxxSettings.getInstance().isShowHostRuns());
        }
        if (autoHost != null) {
            autoHost.setSelected(AxxSettings.getInstance().isAutoHost());
        }
    }

    @Override
    public void disposeUIResources() {
        executable = null;
        watchSlowdown = null;
        startHost = null;
        showHostRuns = null;
        autoHost = null;
    }
}
