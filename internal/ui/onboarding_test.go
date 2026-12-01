package ui

import (
	"strings"
	"testing"
)

func newTestOnboarding() *OnboardingState {
	return &OnboardingState{ShowOnboarding: true, CurrentStep: 0}
}

func TestNextStepWalksThroughWizardAndFinishes(t *testing.T) {
	s := newTestOnboarding()

	wantSteps := []int{1, 2, 3}
	for _, want := range wantSteps {
		if !s.NextStep() {
			t.Fatalf("NextStep from step %d returned false", s.CurrentStep)
		}
		if s.CurrentStep != want {
			t.Fatalf("after NextStep: step = %d, want %d", s.CurrentStep, want)
		}
	}

	if !s.OutputDirSet {
		t.Error("OutputDirSet was not recorded when leaving the output directory step")
	}

	if !s.NextStep() {
		t.Fatal("NextStep on the last step returned false")
	}
	if s.ShowOnboarding {
		t.Error("the wizard was not finished on the last step")
	}
}

func TestPrevStepClampsAtFirstStep(t *testing.T) {
	s := newTestOnboarding()
	s.CurrentStep = 2

	for _, want := range []int{1, 0, 0} {
		s.PrevStep()
		if s.CurrentStep != want {
			t.Fatalf("after PrevStep: step = %d, want %d", s.CurrentStep, want)
		}
	}
}

func TestSkipClosesWizard(t *testing.T) {
	s := newTestOnboarding()
	s.Skip()
	if s.ShowOnboarding {
		t.Error("Skip did not close the wizard")
	}
}

func TestStepDescriptionReportsFFmpegDetection(t *testing.T) {
	s := newTestOnboarding()
	if !strings.Contains(s.StepDescription(1), "not found") {
		t.Error("step 1 should explain that FFmpeg is missing")
	}
	s.FFmpegFound = true
	if !strings.Contains(s.StepDescription(1), "found") || strings.Contains(s.StepDescription(1), "not found") {
		t.Error("step 1 should confirm that FFmpeg was found")
	}
}
