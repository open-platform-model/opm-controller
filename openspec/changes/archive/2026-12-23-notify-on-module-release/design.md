# Design

- **One job, not two.** The wiring check allows one job that reads the cascade key in `release.yml`. A second one would change the shared check, and with it the pin of every receiver.
- **The tag of the controller.** The notify action refuses a tag of the form `opm_controller-vX.Y.Z`. The receiver uses the tag only to wait until that release can be read, and then reads the newest version of every pin. The deployed controller is always released before the module, so its tag is valid and never holds the receiver.
- **The result of the publish job decides,** not the output of release-please. So the recovery dispatch of a module release notifies too, and a draft that was not published does not.
- **A run that releases both** sends one notice, with the new controller tag, after both are done.
- **Not covered:** a failed read of the deployed controller tag fails the notify job. "Re-run failed jobs" or the daily sweep recovers it.
