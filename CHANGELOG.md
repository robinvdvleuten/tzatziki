# Changelog

## [0.2.0](https://github.com/robinvdvleuten/tzatziki/compare/v0.1.1...v0.2.0) (2026-12-04)


### ⚠ BREAKING CHANGES

* FromLocation returns an error for time.Local and for a Location from ToLocation, where it used to write a VTIMEZONE whose TZID was "Local" or empty.
* ToLocation and Resolver.Location refuse a VTIMEZONE whose RRULE is not FREQ=YEARLY, or that has more than 100 observances with an RRULE, with ErrRuleTooExpensive. The error's text changed too.

### Bug Fixes

* accept only yearly rules in time zone definitions ([c1fbf20](https://github.com/robinvdvleuten/tzatziki/commit/c1fbf200d3d041774d7d8a0b8556d840883f6ce2))
* keep the offset before a definition's first change ([170fc21](https://github.com/robinvdvleuten/tzatziki/commit/170fc21ca00d37cf2743a70c3f32bb9ccff2bdb2))
* limit the clock changes of a whole definition ([84aeaae](https://github.com/robinvdvleuten/tzatziki/commit/84aeaae3c285e75f9bde60f6a1d55a69327ed284))
* list each transition of an observance once ([65b29db](https://github.com/robinvdvleuten/tzatziki/commit/65b29db145f12b1e1428df6ce1f373230f418fc4))
* move only plain yearly rules on to 1900 ([e8becf2](https://github.com/robinvdvleuten/tzatziki/commit/e8becf2e9f2902606dab6afbbf82aceb4ed204e3))
* read only valid UTC offsets ([50d17a5](https://github.com/robinvdvleuten/tzatziki/commit/50d17a5a80fd13cd6741fbbe672be2585b129a42))
* refuse the machine's zone behind a libical prefix ([8e75490](https://github.com/robinvdvleuten/tzatziki/commit/8e75490b863a3ba2027f259769a77108c6ee5563))
* refuse to write a TZID that can't be read back ([cbb3220](https://github.com/robinvdvleuten/tzatziki/commit/cbb32200119222ff223f3db049788a0e3f3a71ed))
* stop FromLocation at until after a leap-year search ([786cb80](https://github.com/robinvdvleuten/tzatziki/commit/786cb8097fb1fccf3d7939fcf7bdb9ff42e1797c))

## [0.1.1](https://github.com/robinvdvleuten/tzatziki/compare/v0.1.0...v0.1.1) (2026-11-12)


### Bug Fixes

* catch rrule-go panics when it starts a rule ([#7](https://github.com/robinvdvleuten/tzatziki/issues/7)) ([3627041](https://github.com/robinvdvleuten/tzatziki/commit/36270412e010f81667be2e49739000cb0be2c717))

## 0.1.0 (2026-11-12)


### Features

* read a VTIMEZONE into a Go location ([6ca0a34](https://github.com/robinvdvleuten/tzatziki/commit/6ca0a3439b428783d455a79f80f2dd1d661ad82f))
* resolve the TZIDs of a calendar ([e14750a](https://github.com/robinvdvleuten/tzatziki/commit/e14750aa1522887ec8e2a57e3ba61973f52f5279))
* write a VTIMEZONE for a Go location ([f3cbe33](https://github.com/robinvdvleuten/tzatziki/commit/f3cbe334ed12316d5f5f9d19f25f73d5acb31807))
