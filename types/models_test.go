package types

import (
	"encoding/json"
	"reflect"
	"testing"
)

func TestModelInfoDecodeCatalogMetadata(t *testing.T) {
	t.Parallel()

	flex := "flex"
	specialty := "coding"
	version := MultiAgentVersionV2
	disabled := MultiAgentVersionDisabled
	futureVersion := MultiAgentVersion("v-next")
	defaultAvailability := DaybreakAvailabilityDefault
	futureAvailability := DaybreakAvailability("future-availability")
	enrollmentRequired := DaybreakAvailabilityEnrollmentRequired
	unavailableForModel := DaybreakAvailabilityUnavailableForModel

	// The modern rows use the tagged 0.171.0 and 0.172.0 Model,
	// ModelServiceTier and ModelAccessPrograms contracts.
	tests := []struct {
		name string
		wire string
		want ModelInfo
	}{
		{
			name: "0.171 catalog",
			wire: `{"id":"model","multiAgentVersion":"v2","modelSpecialty":"coding",
				"serviceTiers":[{"id":"flex","name":"Flex","description":"Flexible"},
					{"id":"priority","name":"Priority","description":"Fast"}],"defaultServiceTier":"flex",
				"availableAccessPrograms":{"cyber":["standard","daybreakBlue"]},"additionalSpeedTiers":[]}`,
			want: ModelInfo{
				ID:                 "model",
				MultiAgentVersion:  &version,
				ModelSpecialty:     &specialty,
				DefaultServiceTier: &flex,
				ServiceTiers: []ModelServiceTier{
					{ID: "flex", Name: "Flex", Description: "Flexible"},
					{ID: "priority", Name: "Priority", Description: "Fast"},
				},
				AvailableAccessPrograms: &ModelAccessPrograms{Cyber: []CyberAccessProgram{
					CyberAccessProgramStandard, CyberAccessProgramDaybreakBlue,
				}},
				AdditionalSpeedTiers: []string{},
			},
		},
		{
			name: "0.172 explicit disabled and default",
			wire: `{"multiAgentVersion":"disabled","serviceTiers":[{"id":"flex","name":"Flex","description":"Flexible"}],
				"availableAccessPrograms":{"cyber":["daybreakRed"],"daybreakAvailability":"default"}}`,
			want: ModelInfo{
				MultiAgentVersion: &disabled,
				ServiceTiers:      []ModelServiceTier{{ID: "flex", Name: "Flex", Description: "Flexible"}},
				AvailableAccessPrograms: &ModelAccessPrograms{
					Cyber:                []CyberAccessProgram{CyberAccessProgramDaybreakRed},
					DaybreakAvailability: &defaultAvailability,
				},
			},
		},
		{
			name: "enrollment required",
			wire: `{"availableAccessPrograms":{"daybreakAvailability":"enrollmentRequired"}}`,
			want: ModelInfo{AvailableAccessPrograms: &ModelAccessPrograms{DaybreakAvailability: &enrollmentRequired}},
		},
		{
			name: "unavailable for model",
			wire: `{"availableAccessPrograms":{"daybreakAvailability":"unavailableForModel"}}`,
			want: ModelInfo{AvailableAccessPrograms: &ModelAccessPrograms{DaybreakAvailability: &unavailableForModel}},
		},
		{
			name: "legacy omissions preserve legacy values",
			wire: `{"additionalSpeedTiers":["fast"],"supportsPersonality":true}`,
			want: ModelInfo{AdditionalSpeedTiers: []string{"fast"}, SupportsPersonality: true},
		},
		{
			name: "explicit nulls",
			wire: `{"multiAgentVersion":null,"modelSpecialty":null,"defaultServiceTier":null,
				"serviceTiers":null,"availableAccessPrograms":null}`,
			want: ModelInfo{},
		},
		{
			name: "explicit empty arrays and null availability",
			wire: `{"serviceTiers":[],"availableAccessPrograms":{"cyber":[],"daybreakAvailability":null}}`,
			want: ModelInfo{ServiceTiers: []ModelServiceTier{}, AvailableAccessPrograms: &ModelAccessPrograms{Cyber: []CyberAccessProgram{}}},
		},
		{
			name: "future enum values",
			wire: `{"multiAgentVersion":"v-next","availableAccessPrograms":{"cyber":["future-program","standard"],
				"daybreakAvailability":"future-availability"}}`,
			want: ModelInfo{
				MultiAgentVersion: &futureVersion,
				AvailableAccessPrograms: &ModelAccessPrograms{
					Cyber:                []CyberAccessProgram{"future-program", CyberAccessProgramStandard},
					DaybreakAvailability: &futureAvailability,
				},
			},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			var got ModelInfo
			if err := json.Unmarshal([]byte(test.wire), &got); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, test.want) {
				t.Errorf("decoded model = %#v, want %#v", got, test.want)
			}
		})
	}
}
