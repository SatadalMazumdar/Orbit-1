// SPDX-License-Identifier: GPL-3.0-or-later
// Home (feature "home", PROTOCOL 54), live: the agent's "home" event ({"changed":true}, at most twice a second) only
// says something changed, so this bumps a counter that the Home page watches to fetch GET /api/home again.
export const homeLive = $state({ tick: 0 });

export function onHomeEvent() { homeLive.tick++; }
