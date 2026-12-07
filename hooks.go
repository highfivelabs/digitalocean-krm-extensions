// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

package extensions

import "github.com/highfivelabs/krm-rest-runtime/reconciler"

// Hooks change request bodies before they are sent, by kind. DigitalOcean's
// kinds need none.
var Hooks = map[string][]reconciler.Hook{}
