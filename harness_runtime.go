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
			name := spec.Image.Registry + "/" + spec.Image.Repository
			ref := imageRef(name, spec.Image.Tag, spec.Image.Digest, desired)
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

// imageRef writes the API's image in the form the spec uses, so that an
// unchanged reference compares equal: with a tag, a digest, both or neither.
func imageRef(name, tag, digest, desired string) string {
	tagged := name
	if tag != "" {
		tagged += ":" + tag
	}
	if digest != "" {
		if desired == name+"@"+digest || desired == tagged+"@"+digest {
			return desired
		}
		// A digest pins the image, so a tag the API does not report back
		// is taken from the spec.
		if tag == "" && strings.HasPrefix(desired, name+":") && strings.HasSuffix(desired, "@"+digest) {
			return desired
		}
		if strings.Contains(desired, "@") {
			return name + "@" + digest
		}
	}
	if tag == "latest" && desired == name {
		return name
	}
	return tagged
}
