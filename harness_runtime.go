// Copyright 2026 High Five Labs
// SPDX-License-Identifier: Apache-2.0

package extensions

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/highfivelabs/krm-rest-runtime/descriptor"
	"github.com/highfivelabs/krm-rest-runtime/rest"
)

func projectHarnessTemplateBuild(_ context.Context, api *rest.Client, _ *descriptor.Kind, _ map[string]string, body map[string]any) error {
	desired, _ := body["source_oci_ref"].(string)
	projectAPIReads(api, func(fields map[string]json.RawMessage) error {
		return templateBuildSource(fields, desired)
	})
	return nil
}

func templateBuildSource(fields map[string]json.RawMessage, desired string) error {
	var template map[string]json.RawMessage
	if json.Unmarshal(fields["template"], &template) != nil || template == nil {
		return errors.New("DigitalOcean returned an invalid template")
	}
	if raw, present := template["spec"]; present {
		var spec struct {
			BaseTemplate string `json:"base_template"`
			Image        struct {
				Registry   string `json:"registry"`
				Repository string `json:"repository"`
				Tag        string `json:"tag"`
				Digest     string `json:"digest"`
			} `json:"image"`
		}
		if json.Unmarshal(raw, &spec) != nil {
			return errors.New("DigitalOcean returned an invalid template source")
		}
		if spec.BaseTemplate != "" {
			template["base_template"], _ = json.Marshal(spec.BaseTemplate)
		}
		if spec.Image.Registry != "" && spec.Image.Repository != "" {
			ref := spec.Image.Registry + "/" + spec.Image.Repository
			if spec.Image.Digest != "" && strings.Contains(desired, "@") {
				ref += "@" + spec.Image.Digest
			} else if spec.Image.Tag != "" && !(spec.Image.Tag == "latest" && desired == ref) {
				ref += ":" + spec.Image.Tag
			}
			template["source_oci_ref"], _ = json.Marshal(ref)
		}
	}
	encoded, err := json.Marshal(template)
	if err != nil {
		return err
	}
	fields["template"] = encoded
	return nil
}
