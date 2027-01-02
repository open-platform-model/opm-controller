/*
Copyright 2026.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package main

import (
	"flag"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/open-platform-model/opm-controller/internal/reconcile"
)

var _ = Describe("validateDriftRenderInterval", func() {
	DescribeTable("accepts zero and positive intervals, refuses negative ones",
		func(d time.Duration, wantErr bool) {
			err := validateDriftRenderInterval(d)
			if wantErr {
				Expect(err).To(MatchError(ContainSubstring("--drift-render-interval")))
				return
			}
			Expect(err).NotTo(HaveOccurred())
		},
		Entry("the default", 30*time.Minute, false),
		Entry("zero disables the skip", time.Duration(0), false),
		Entry("negative", -time.Minute, true),
	)
})

var _ = Describe("validateRenderTimeout", func() {
	DescribeTable("accepts zero and positive timeouts, refuses negative ones",
		func(d time.Duration, wantErr bool) {
			err := validateRenderTimeout(d)
			if wantErr {
				Expect(err).To(MatchError(ContainSubstring("--render-timeout")))
				return
			}
			Expect(err).NotTo(HaveOccurred())
		},
		Entry("the default", defaultRenderTimeout, false),
		Entry("zero disables the deadline", time.Duration(0), false),
		Entry("negative", -time.Second, true),
	)
})

var _ = Describe("--render-timeout", func() {
	It("defaults to ten minutes", func() {
		Expect(defaultRenderTimeout).To(Equal(10 * time.Minute))

		fs := flag.NewFlagSet("test", flag.ContinueOnError)
		var d time.Duration
		registerRenderTimeoutFlag(fs, &d)
		Expect(fs.Lookup("render-timeout").DefValue).To(Equal("10m0s"))
		Expect(fs.Parse(nil)).To(Succeed())
		Expect(d).To(Equal(10 * time.Minute))
	})
})

var _ = Describe("validateInstanceReconcileInterval", func() {
	DescribeTable("accepts zero and positive intervals, refuses negative ones",
		func(d time.Duration, wantErr bool) {
			err := validateInstanceReconcileInterval(d)
			if wantErr {
				Expect(err).To(MatchError(ContainSubstring("--instance-reconcile-interval")))
				return
			}
			Expect(err).NotTo(HaveOccurred())
		},
		Entry("the default", defaultInstanceReconcileInterval, false),
		Entry("zero disables the periodic reconcile", time.Duration(0), false),
		Entry("negative", -time.Second, true),
	)
})

var _ = Describe("--instance-reconcile-interval", func() {
	It("defaults to ten minutes", func() {
		fs := flag.NewFlagSet("test", flag.ContinueOnError)
		var d time.Duration
		registerInstanceReconcileIntervalFlag(fs, &d)
		Expect(fs.Lookup("instance-reconcile-interval").DefValue).To(Equal("10m0s"))
		Expect(fs.Parse(nil)).To(Succeed())
		Expect(d).To(Equal(10 * time.Minute))
	})
})

var _ = Describe("The limits of undoing", func() {
	const triesFlag, pauseFlag = "--drift-max-tries", "--drift-max-pause"

	// limitsOf starts as the controller does with args.
	limitsOf := func(args ...string) (reconcile.UndoLimits, error) {
		GinkgoHelper()
		fs := flag.NewFlagSet("test", flag.ContinueOnError)
		fs.SetOutput(GinkgoWriter)
		var limits reconcile.UndoLimits
		registerDriftLimitFlags(fs, &limits)
		Expect(fs.Parse(args)).To(Succeed())
		return limits, validateDriftLimits(limits)
	}

	It("are 20 tries and one hour without a flag", func() {
		limits, err := limitsOf()
		Expect(err).NotTo(HaveOccurred())
		Expect(limits.MaxTries).To(Equal(20))
		Expect(limits.MaxPause).To(Equal(time.Hour))
	})

	It("are what the flags say", func() {
		limits, err := limitsOf(triesFlag+"=1", pauseFlag+"=15s")
		Expect(err).NotTo(HaveOccurred())
		Expect(limits.MaxTries).To(Equal(1))
		Expect(limits.MaxPause).To(Equal(15 * time.Second))
	})

	DescribeTable("refuse a wrong value and name its flag",
		func(flagName, value string) {
			_, err := limitsOf(flagName + "=" + value)
			Expect(err).To(MatchError(ContainSubstring(flagName)))
		},
		Entry("no try", triesFlag, "0"),
		Entry("fewer than none", triesFlag, "-1"),
		Entry("no pause", pauseFlag, "0s"),
		Entry("a pause below zero", pauseFlag, "-1s"),
	)
})

var _ = Describe("--default-prune", func() {
	parse := func(args ...string) (bool, error) {
		fs := flag.NewFlagSet("test", flag.ContinueOnError)
		fs.SetOutput(GinkgoWriter)
		var prune bool
		registerDefaultPruneFlag(fs, &prune)
		Expect(fs.Lookup("default-prune")).NotTo(BeNil(), "the parameter exists")
		err := fs.Parse(args)
		return prune, err
	}

	DescribeTable("is a boolean that is false when it is not given",
		func(want bool, args ...string) {
			prune, err := parse(args...)
			Expect(err).NotTo(HaveOccurred())
			Expect(prune).To(Equal(want))
		},
		Entry("not given", false),
		Entry("given", true, "--default-prune"),
		Entry("given as true", true, "--default-prune=true"),
		Entry("given as false", false, "--default-prune=false"),
	)

	It("refuses a value that is no boolean", func() {
		_, err := parse("--default-prune=ture")
		Expect(err).To(HaveOccurred())
	})
})
