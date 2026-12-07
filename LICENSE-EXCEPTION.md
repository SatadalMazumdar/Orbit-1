# Additional permission (GPL-3.0 section 7) for the Android app

Orbit is licensed under the GNU General Public License, version 3 or (at your option) any later version
([LICENSE](LICENSE)). The Android app in `android/` is built with the Google Play services client libraries
(location, QR code scanner) and the Google ML Kit client libraries they bring in. Those libraries are not free
software: they come under the Android Software Development Kit License and the ML Kit Terms of Service
([docs/DEPENDENCY_LICENSES.md](docs/DEPENDENCY_LICENSES.md), item 1). So that the Android app can be conveyed by
anyone under the GPL, the copyright holders of Orbit give this additional permission:

> Additional permission under GNU GPL version 3 section 7
>
> If you modify this Program, or any covered work, by linking or combining it with the Google Play services
> client libraries or the Google ML Kit client libraries (or a modified version of those libraries), containing
> parts covered by the terms of the Android Software Development Kit License or the ML Kit Terms of Service, the
> licensors of this Program grant you additional permission to convey the resulting work. Corresponding Source
> for a non-source form of such a combination shall not include the source code for the parts of those libraries
> used as well as that of the covered work.

This permission applies to the code in `android/` and to the shared code it is built from. It changes nothing for
the desktop agent, the dashboard or the iPhone app, which contain no such libraries. Contributions to `android/`
are accepted under GPL-3.0-or-later with this additional permission.

You may remove this permission from your own modified copies, as section 7 of the GPL allows.
