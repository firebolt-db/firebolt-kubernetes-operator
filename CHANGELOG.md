# Changelog

## [0.18.1](https://github.com/firebolt-db/firebolt-kubernetes-operator/compare/firebolt-operator-v0.18.0...firebolt-operator-v0.18.1) (2026-12-29)


### Dependencies

* **deps:** bump engine/metadata to 5.0.0-pre.0.20261224173633.b214a81315e4 ([#365](https://github.com/firebolt-db/firebolt-kubernetes-operator/issues/365)) ([93428a1](https://github.com/firebolt-db/firebolt-kubernetes-operator/commit/93428a1990903a0fdea650ac6da4a6efefaa4855))
* **deps:** bump the go group across 1 directory with 7 updates ([#362](https://github.com/firebolt-db/firebolt-kubernetes-operator/issues/362)) ([cf1b818](https://github.com/firebolt-db/firebolt-kubernetes-operator/commit/cf1b818b21b70fa08948199d65eb898807491e8f))

## [0.18.0](https://github.com/firebolt-db/firebolt-kubernetes-operator/compare/firebolt-operator-v0.17.17...firebolt-operator-v0.18.0) (2026-12-21)


### Features

* **controller:** keep an idle engine up while it is not safe to stop (FB-6279) ([#359](https://github.com/firebolt-db/firebolt-kubernetes-operator/issues/359)) ([a327481](https://github.com/firebolt-db/firebolt-kubernetes-operator/commit/a3274814dad3b6b2a7997ffd264ab91c94834ff3))


### Dependencies

* **deps:** bump engine/metadata to 5.0.0-pre.0.20261221081559.ca4f4c838e02 ([#361](https://github.com/firebolt-db/firebolt-kubernetes-operator/issues/361)) ([236856a](https://github.com/firebolt-db/firebolt-kubernetes-operator/commit/236856aa6fcfff8b35acf68698732d385a8a61b9))

## [0.17.17](https://github.com/firebolt-db/firebolt-kubernetes-operator/compare/firebolt-operator-v0.17.16...firebolt-operator-v0.17.17) (2026-12-18)


### Dependencies

* **deps:** bump golang from 1.27.3 to 1.27.4 in the docker group ([#349](https://github.com/firebolt-db/firebolt-kubernetes-operator/issues/349)) ([74c9001](https://github.com/firebolt-db/firebolt-kubernetes-operator/commit/74c9001e1697710a85487b793678012f781f427e))

## [0.17.16](https://github.com/firebolt-db/firebolt-kubernetes-operator/compare/firebolt-operator-v0.17.15...firebolt-operator-v0.17.16) (2026-12-17)


### Bug Fixes

* **controller:** run the metadata service as a StatefulSet (FB-6328) ([#355](https://github.com/firebolt-db/firebolt-kubernetes-operator/issues/355)) ([afbed7b](https://github.com/firebolt-db/firebolt-kubernetes-operator/commit/afbed7bf8908f74f3eab44ec3b071074b79896bf))

## [0.17.15](https://github.com/firebolt-db/firebolt-kubernetes-operator/compare/firebolt-operator-v0.17.14...firebolt-operator-v0.17.15) (2026-12-14)


### Bug Fixes

* **controller:** only protect metadata_endpoint under instance.multi_engine (FB-6285) ([ca03b0c](https://github.com/firebolt-db/firebolt-kubernetes-operator/commit/ca03b0c68b7662c24eb7910686ffe6cf3703c853))


### Dependencies

* **deps:** bump engine/metadata to 5.0.0-pre.0.20261129211559.4302a8d2391f ([38b44dc](https://github.com/firebolt-db/firebolt-kubernetes-operator/commit/38b44dc31a239697ba5bbfca1e15cb477434563e))
* **deps:** bump engine/metadata to 5.0.0-pre.0.20261212112013.0e238db8f559 ([32052c9](https://github.com/firebolt-db/firebolt-kubernetes-operator/commit/32052c9178a018d4483c29f4269bdad07b9ac23e))

## [0.17.14](https://github.com/firebolt-db/firebolt-kubernetes-operator/compare/firebolt-operator-v0.17.13...firebolt-operator-v0.17.14) (2026-11-23)


### Dependencies

* **deps:** bump engine/metadata to 5.0.0-pre.0.20261120174054.3c6146c2c04d ([cec5d13](https://github.com/firebolt-db/firebolt-kubernetes-operator/commit/cec5d1393d46440800e5e61697f20cc6aaa2b772))
* **deps:** bump go.opentelemetry.io/otel/sdk from 1.45.0 to 1.47.0 ([0444dbf](https://github.com/firebolt-db/firebolt-kubernetes-operator/commit/0444dbf574be476f0536c0e1aa07178a907b9765))

## [0.17.13](https://github.com/firebolt-db/firebolt-kubernetes-operator/compare/firebolt-operator-v0.17.12...firebolt-operator-v0.17.13) (2026-11-17)


### Dependencies

* **deps:** bump github.com/onsi/ginkgo/v2 ([64ca11c](https://github.com/firebolt-db/firebolt-kubernetes-operator/commit/64ca11ccf3f2f7373bc268383fec3669dbe3847e))
* **deps:** bump go.opentelemetry.io/otel/trace from 1.45.0 to 1.47.0 ([00be4c7](https://github.com/firebolt-db/firebolt-kubernetes-operator/commit/00be4c75cc5e08ce883ced00208d0a38fa7086c4))

## [0.17.12](https://github.com/firebolt-db/firebolt-kubernetes-operator/compare/firebolt-operator-v0.17.11...firebolt-operator-v0.17.12) (2026-11-16)


### Dependencies

* **deps:** bump engine/metadata to 5.0.0-pre.0.20261114125429.c7292e78e3ad ([c0b074f](https://github.com/firebolt-db/firebolt-kubernetes-operator/commit/c0b074fac002ab51731cb8e77657ac255ca65c31))

## [0.17.11](https://github.com/firebolt-db/firebolt-kubernetes-operator/compare/firebolt-operator-v0.17.10...firebolt-operator-v0.17.11) (2026-11-11)


### Bug Fixes

* **controller:** enforce minimum poll, drain-check, and certificate renewal intervals (FB-5025) ([ad767c6](https://github.com/firebolt-db/firebolt-kubernetes-operator/commit/ad767c6fc76149feb18545c7e8c957b50cc10f34))

## [0.17.10](https://github.com/firebolt-db/firebolt-kubernetes-operator/compare/firebolt-operator-v0.17.9...firebolt-operator-v0.17.10) (2026-11-10)


### Dependencies

* **deps:** bump github.com/cert-manager/cert-manager ([9ecefa7](https://github.com/firebolt-db/firebolt-kubernetes-operator/commit/9ecefa7e947d154ad8679fd31142c3c5dd3f0ab2))
* **deps:** bump engine/metadata to 5.0.0-pre.0.20261108141408.b3ab186ea45b ([97640c8](https://github.com/firebolt-db/firebolt-kubernetes-operator/commit/97640c88157a91ee0c624e1d903b9dadad3f5410))
* **deps:** bump the go group with 4 updates ([f600fe3](https://github.com/firebolt-db/firebolt-kubernetes-operator/commit/f600fe32ae9dfd031bb405a8084467faf68b0d40))

## [0.17.9](https://github.com/firebolt-db/firebolt-kubernetes-operator/compare/firebolt-operator-v0.17.8...firebolt-operator-v0.17.9) (2026-11-05)


### Dependencies

* **deps:** bump engine/metadata to 5.0.0-pre.0.20261104152650.81283bfcbc6c ([e8e2f88](https://github.com/firebolt-db/firebolt-kubernetes-operator/commit/e8e2f883413338ab4cf8e5b7097433a0f6f66a4e))

## [0.17.8](https://github.com/firebolt-db/firebolt-kubernetes-operator/compare/firebolt-operator-v0.17.7...firebolt-operator-v0.17.8) (2026-11-05)


### Bug Fixes

* **api:** reject malformed instance ULIDs ([cfc27b5](https://github.com/firebolt-db/firebolt-kubernetes-operator/commit/cfc27b559f34b057d510e1999db49cde84100e61))

## [0.17.7](https://github.com/firebolt-db/firebolt-kubernetes-operator/compare/firebolt-operator-v0.17.6...firebolt-operator-v0.17.7) (2026-10-26)


### Dependencies

* **deps:** bump engine/metadata to 5.0.0-pre.0.20261025203222.b00c195f2eaf ([#278](https://github.com/firebolt-db/firebolt-kubernetes-operator/issues/278)) ([97f4237](https://github.com/firebolt-db/firebolt-kubernetes-operator/commit/97f423775dbe4dca3bac69054732699bc606df9b))

## [0.17.6](https://github.com/firebolt-db/firebolt-kubernetes-operator/compare/firebolt-operator-v0.17.5...firebolt-operator-v0.17.6) (2026-10-25)


### Bug Fixes

* **controller:** fan out wake-demand scrapes so slow agents do not stall the poll (FB-4771) ([#286](https://github.com/firebolt-db/firebolt-kubernetes-operator/issues/286)) ([06b703f](https://github.com/firebolt-db/firebolt-kubernetes-operator/commit/06b703f1050755d22a5f5c0cfcaf2153127df2ee))
* **docker:** build with Go 1.27.3 for the eMudhra CA blocklist (FB-5055) ([#297](https://github.com/firebolt-db/firebolt-kubernetes-operator/issues/297)) ([78677c2](https://github.com/firebolt-db/firebolt-kubernetes-operator/commit/78677c28006a21e077b70f987fc98f9f9a3e5cad))
* **engine:** cap spec.replicas and autoStop.activeReplicas at 256 (FB-4770) ([#285](https://github.com/firebolt-db/firebolt-kubernetes-operator/issues/285)) ([625594a](https://github.com/firebolt-db/firebolt-kubernetes-operator/commit/625594a24e1fa596b8f147bb917de35cb533bd5c))


### Dependencies

* **deps:** bump the go group with 2 updates ([#294](https://github.com/firebolt-db/firebolt-kubernetes-operator/issues/294)) ([83b0121](https://github.com/firebolt-db/firebolt-kubernetes-operator/commit/83b01212e56ef7889ae8519d929ede93906d3bdd))
* **deps:** bump the go group with 6 updates ([#283](https://github.com/firebolt-db/firebolt-kubernetes-operator/issues/283)) ([ca5bd1e](https://github.com/firebolt-db/firebolt-kubernetes-operator/commit/ca5bd1e99daeb9ef1c2e568821d08baf9ee0f230))

## [0.17.5](https://github.com/firebolt-db/firebolt-kubernetes-operator/compare/firebolt-operator-v0.17.4...firebolt-operator-v0.17.5) (2026-10-09)


### Bug Fixes

* **autostop:** consume engine idle duration (FB-4043) ([#261](https://github.com/firebolt-db/firebolt-kubernetes-operator/issues/261)) ([f0ea669](https://github.com/firebolt-db/firebolt-kubernetes-operator/commit/f0ea6699d31632f9fb2903613e7c01d2127331a9))
* **controller:** preserve wake demand through query handoff (FB-4574) ([#281](https://github.com/firebolt-db/firebolt-kubernetes-operator/issues/281)) ([c02f383](https://github.com/firebolt-db/firebolt-kubernetes-operator/commit/c02f3831554cf7b69501a346907b93ec37ebc5e9))
* **controller:** resolve cluster-scoped engine classes in the spec.id canonicalize check (FB-3978) ([#240](https://github.com/firebolt-db/firebolt-kubernetes-operator/issues/240)) ([0c9e549](https://github.com/firebolt-db/firebolt-kubernetes-operator/commit/0c9e5497dca22eba227ae48ae02585fcee08d2ab))


### Dependencies

* **deps:** bump github.com/cert-manager/cert-manager from 1.21.1 to 1.21.2 ([#271](https://github.com/firebolt-db/firebolt-kubernetes-operator/issues/271)) ([7451404](https://github.com/firebolt-db/firebolt-kubernetes-operator/commit/7451404ce053849b48cf9e044e205da6fd3ca8b5))
* **deps:** bump github.com/onsi/ginkgo/v2 from 2.32.1 to 2.32.2 in the ginkgo-gomega group across 1 directory ([#270](https://github.com/firebolt-db/firebolt-kubernetes-operator/issues/270)) ([6399706](https://github.com/firebolt-db/firebolt-kubernetes-operator/commit/6399706e5157e62ab1c1c1c4929ddbbc2c86158b))
* **deps:** bump github.com/prometheus/client_model from 0.6.2 to 0.6.3 in the prometheus group across 1 directory ([#258](https://github.com/firebolt-db/firebolt-kubernetes-operator/issues/258)) ([5db9cd3](https://github.com/firebolt-db/firebolt-kubernetes-operator/commit/5db9cd369a4a52c3709582bcdaef09c4331e1756))
* **deps:** bump golang from 1.27.0 to 1.27.1 ([#230](https://github.com/firebolt-db/firebolt-kubernetes-operator/issues/230)) ([af3bb79](https://github.com/firebolt-db/firebolt-kubernetes-operator/commit/af3bb79748be7621a95d121e6b6e76c89935ac60))
* **deps:** bump google.golang.org/grpc from 1.82.1 to 1.83.2 ([#246](https://github.com/firebolt-db/firebolt-kubernetes-operator/issues/246)) ([f29011d](https://github.com/firebolt-db/firebolt-kubernetes-operator/commit/f29011d5c20335419883f9758463b852a035a2d4))
* **deps:** bump engine/metadata to 5.0.0-pre.0.20260927210425.e91cd5bd17f8 ([#276](https://github.com/firebolt-db/firebolt-kubernetes-operator/issues/276)) ([e152984](https://github.com/firebolt-db/firebolt-kubernetes-operator/commit/e1529849073f708bea3db9e7d6ddb2f435e957da))
* **deps:** bump the ginkgo-gomega group with 2 updates ([#277](https://github.com/firebolt-db/firebolt-kubernetes-operator/issues/277)) ([fe9eb64](https://github.com/firebolt-db/firebolt-kubernetes-operator/commit/fe9eb644ec36383676799e28c57c32058b043efb))
* **deps:** bump the kubernetes group across 1 directory with 4 updates ([#259](https://github.com/firebolt-db/firebolt-kubernetes-operator/issues/259)) ([a2af289](https://github.com/firebolt-db/firebolt-kubernetes-operator/commit/a2af289071ce4f69e19daf0f47976342724d9c56))

## [0.17.4](https://github.com/firebolt-db/firebolt-kubernetes-operator/compare/firebolt-operator-v0.17.3...firebolt-operator-v0.17.4) (2026-09-22)


### Dependencies

* **deps:** bump engine/metadata to 5.0.0-pre.0.20260919171525.9ed9aa5797b1 ([#269](https://github.com/firebolt-db/firebolt-kubernetes-operator/issues/269)) ([0d10e99](https://github.com/firebolt-db/firebolt-kubernetes-operator/commit/0d10e9912b422e3f0f8652b9e3051306b6618c2f))

## [0.17.3](https://github.com/firebolt-db/firebolt-kubernetes-operator/compare/firebolt-operator-v0.17.2...firebolt-operator-v0.17.3) (2026-09-14)


### Dependencies

* **deps:** bump engine/metadata to 5.0.0-pre.0.20260913062549.46f99a651d56 ([#257](https://github.com/firebolt-db/firebolt-kubernetes-operator/issues/257)) ([2864abe](https://github.com/firebolt-db/firebolt-kubernetes-operator/commit/2864abeccb6e73a978495056ba7c08793b036fab))

## [0.17.2](https://github.com/firebolt-db/firebolt-kubernetes-operator/compare/firebolt-operator-v0.17.1...firebolt-operator-v0.17.2) (2026-09-11)


### Bug Fixes

* **gateway:** hold admission open for endpoint propagation before the preStop drain (FB-4108) ([#254](https://github.com/firebolt-db/firebolt-kubernetes-operator/issues/254)) ([69fd8d7](https://github.com/firebolt-db/firebolt-kubernetes-operator/commit/69fd8d7d370fcd8e45e6c0eeb2864459fb8f0194))


### Dependencies

* **deps:** bump github.com/onsi/gomega from 1.42.1 to 1.43.0 in the ginkgo-gomega group ([#228](https://github.com/firebolt-db/firebolt-kubernetes-operator/issues/228)) ([236a68c](https://github.com/firebolt-db/firebolt-kubernetes-operator/commit/236a68cb750f6dbcfe12b8dc25f8f40c1c80cd1e))

## [0.17.1](https://github.com/firebolt-db/firebolt-kubernetes-operator/compare/firebolt-operator-v0.17.0...firebolt-operator-v0.17.1) (2026-09-11)


### Bug Fixes

* **controller:** answer /healthz with any query string at the gateway (FB-3826) ([#223](https://github.com/firebolt-db/firebolt-kubernetes-operator/issues/223)) ([49ccd34](https://github.com/firebolt-db/firebolt-kubernetes-operator/commit/49ccd3421ec68202c1c4d821e941df0e3b331a38))
* **gateway:** advertise ALPN on the TLS listener (FB-4003) ([#248](https://github.com/firebolt-db/firebolt-kubernetes-operator/issues/248)) ([b408ad2](https://github.com/firebolt-db/firebolt-kubernetes-operator/commit/b408ad26bd891704265780d5dda0107248d181b6))
* **gateway:** drain the query listener in preStop instead of sleeping (FB-4002) ([#247](https://github.com/firebolt-db/firebolt-kubernetes-operator/issues/247)) ([239d3df](https://github.com/firebolt-db/firebolt-kubernetes-operator/commit/239d3df1244a6ed62ff25f0b18eab5ea487729e2))
* **gateway:** probe routability through Envoy before releasing held wake queries (FB-3986) ([#249](https://github.com/firebolt-db/firebolt-kubernetes-operator/issues/249)) ([2bfc9ec](https://github.com/firebolt-db/firebolt-kubernetes-operator/commit/2bfc9ec31abf7f0be5b95013d2fb717a7a99da83))
* **gateway:** retry only conditions that precede request delivery (FB-3097) ([#244](https://github.com/firebolt-db/firebolt-kubernetes-operator/issues/244)) ([f9b9f34](https://github.com/firebolt-db/firebolt-kubernetes-operator/commit/f9b9f342a806ce6da679621f16670c82004f9c97))


### Dependencies

* **deps:** bump default engine/metadata image tags ([#251](https://github.com/firebolt-db/firebolt-kubernetes-operator/issues/251)) ([#251](https://github.com/firebolt-db/firebolt-kubernetes-operator/issues/251)) ([3df0754](https://github.com/firebolt-db/firebolt-kubernetes-operator/commit/3df075448e4f2ec42a2e5e68a72b93a1763d82f3))

## [0.17.0](https://github.com/firebolt-db/firebolt-kubernetes-operator/compare/firebolt-operator-v0.16.0...firebolt-operator-v0.17.0) (2026-09-09)


### Features

* **telemetry:** stamp DO_NOT_TRACK=1 on deployed engines when telemetry is disabled (FB-1354) ([a195aa7](https://github.com/firebolt-db/firebolt-kubernetes-operator/commit/a195aa7368a6e5f0c1948096069e5132f29ff653))


### Bug Fixes

* **telemetry:** skip DO_NOT_TRACK injection when the template already sets it ([b7d1d7d](https://github.com/firebolt-db/firebolt-kubernetes-operator/commit/b7d1d7d868fbf7db13514dca699d354c23dbe096))

## [0.16.0](https://github.com/firebolt-db/firebolt-kubernetes-operator/compare/firebolt-operator-v0.15.0...firebolt-operator-v0.16.0) (2026-09-09)


### ⚠ BREAKING CHANGES

* **metrics:** the engine metrics' instance label is now firebolt_io_instance. Dashboards and rules that filtered, grouped or joined engine series on instance must read firebolt_io_instance.

### Features

* **metrics:** name the engine metrics' instance label firebolt_io_instance (FB-3633) ([f31cb8e](https://github.com/firebolt-db/firebolt-kubernetes-operator/commit/f31cb8ee8fbc7159fafd62f93617579281f8a089))

## [0.15.0](https://github.com/firebolt-db/firebolt-kubernetes-operator/compare/firebolt-operator-v0.14.1...firebolt-operator-v0.15.0) (2026-09-07)


### Features

* **controller:** overlay automountServiceAccountToken from preset and class (FB-3833) ([#224](https://github.com/firebolt-db/firebolt-kubernetes-operator/issues/224)) ([c54f0ea](https://github.com/firebolt-db/firebolt-kubernetes-operator/commit/c54f0ea6f75d24d25f1033169dacda8332a73775))


### Dependencies

* **deps:** bump engine/metadata to 5.0.0-pre.0.20260907054900.7676b5def2cd ([#225](https://github.com/firebolt-db/firebolt-kubernetes-operator/issues/225)) ([c47c9b7](https://github.com/firebolt-db/firebolt-kubernetes-operator/commit/c47c9b7267c080f21ed7c314508aa22338a3e895))

## [0.14.1](https://github.com/firebolt-db/firebolt-kubernetes-operator/compare/firebolt-operator-v0.14.0...firebolt-operator-v0.14.1) (2026-09-04)


### Bug Fixes

* **controller:** always pull metadata image when metadataNG is set (FB-3815) ([#220](https://github.com/firebolt-db/firebolt-kubernetes-operator/issues/220)) ([dbd7f3a](https://github.com/firebolt-db/firebolt-kubernetes-operator/commit/dbd7f3a97ff4cf3263dc15a11899b5cc33b0f077))

## [0.14.0](https://github.com/firebolt-db/firebolt-kubernetes-operator/compare/firebolt-operator-v0.13.1...firebolt-operator-v0.14.0) (2026-09-03)


### Features

* **api:** two-hop OIDC providers and claim-to-role mapping (FB-3573) ([#213](https://github.com/firebolt-db/firebolt-kubernetes-operator/issues/213)) ([9b79ee3](https://github.com/firebolt-db/firebolt-kubernetes-operator/commit/9b79ee3357ddce1b329cba6424f5e95b3f55e236))

## [0.13.1](https://github.com/firebolt-db/firebolt-kubernetes-operator/compare/firebolt-operator-v0.13.0...firebolt-operator-v0.13.1) (2026-09-03)


### Bug Fixes

* **controller:** cap engine metrics scrape body at 1MiB (FB-2539) ([#214](https://github.com/firebolt-db/firebolt-kubernetes-operator/issues/214)) ([26c40b2](https://github.com/firebolt-db/firebolt-kubernetes-operator/commit/26c40b240ea8c7f28be11407c13e980782c58bf6))

## [0.13.0](https://github.com/firebolt-db/firebolt-kubernetes-operator/compare/firebolt-operator-v0.12.0...firebolt-operator-v0.13.0) (2026-09-02)


### Features

* **controller:** render a pensieve_duck config document for metadata-ng (FB-3701) ([c718e8a](https://github.com/firebolt-db/firebolt-kubernetes-operator/commit/c718e8ae8a0712225f03a222ee79a127fcb54597))

## [0.12.0](https://github.com/firebolt-db/firebolt-kubernetes-operator/compare/firebolt-operator-v0.11.0...firebolt-operator-v0.12.0) (2026-09-01)


### Features

* **api:** add ClusterFireboltEngineClass and namespaced-first engineClassRef (FB-3522) ([#188](https://github.com/firebolt-db/firebolt-kubernetes-operator/issues/188)) ([f56fc56](https://github.com/firebolt-db/firebolt-kubernetes-operator/commit/f56fc5652ab9f1334df520fc23ed989f1ad4c338))
* verify external postgres server identity ([#183](https://github.com/firebolt-db/firebolt-kubernetes-operator/issues/183)) ([#184](https://github.com/firebolt-db/firebolt-kubernetes-operator/issues/184)) ([128bfaa](https://github.com/firebolt-db/firebolt-kubernetes-operator/commit/128bfaaeb115a303138ac78f8eb823d830ff22c5))


### Dependencies

* **deps:** bump golang from 1.26.6 to 1.27.0 ([#203](https://github.com/firebolt-db/firebolt-kubernetes-operator/issues/203)) ([fb44622](https://github.com/firebolt-db/firebolt-kubernetes-operator/commit/fb446220882cdf6217335266808436c94a07be96))
* **deps:** bump engine/metadata to 5.0.0-pre.0.20260830212212.426f0e955f24 ([1fef24f](https://github.com/firebolt-db/firebolt-kubernetes-operator/commit/1fef24fe565b7412a5498db4c3c1d5dfc83585d8))
* **deps:** bump engine/metadata to 5.0.0-pre.0.20260831081410.a005be0f9030 ([#204](https://github.com/firebolt-db/firebolt-kubernetes-operator/issues/204)) ([34284c2](https://github.com/firebolt-db/firebolt-kubernetes-operator/commit/34284c22a43dc3ec0776ee67f0e81a7b27dff549))
* **deps:** bump the kubernetes group with 4 updates ([#202](https://github.com/firebolt-db/firebolt-kubernetes-operator/issues/202)) ([e1f609a](https://github.com/firebolt-db/firebolt-kubernetes-operator/commit/e1f609a02f557a7ff7b697355d40ca89c03ed022))

## [0.11.0](https://github.com/firebolt-db/firebolt-kubernetes-operator/compare/firebolt-operator-v0.10.2...firebolt-operator-v0.11.0) (2026-08-29)


### ⚠ BREAKING CHANGES

* **Upgrade the CRDs to firebolt-operator-crds 0.6.0 before you roll out this operator.** If you install CRDs from the `firebolt-operator-crds` chart, `helm upgrade` it first. If you rely on the `firebolt-operator` chart's bundled `crds/` directory, Helm never upgrades CRDs from there, so you have to apply the updated `fireboltinstances.yaml` yourself.
* This operator patches existing `FireboltInstance.spec.id` values to lowercase. Against an older CRD that update is rejected at admission, the engine still receives an uppercase `instance.id`, and it will not start. Recovery is to upgrade the CRDs, or to roll this operator back.
* Requires engine **and** metadata image `release-5.0.0-pre.0.20260828194119.d0f954993097` or newer. That is this release's default.
* New and canonicalized instance ids are lowercase Crockford ULIDs.
* If you pin engine or metadata images, bump **both** pins in the same change. While either resolved image is below that floor the operator leaves `spec.id` as it is and reports `InstanceIDCanonical=False`.

### Features

* **api:** mint lowercase FireboltInstance spec.id and allow case-only updates (FB-3516) ([#187](https://github.com/firebolt-db/firebolt-kubernetes-operator/issues/187)) ([96310be](https://github.com/firebolt-db/firebolt-kubernetes-operator/commit/96310beb7be2952d6b276c2384df1fa5e9188548))

## [0.10.2](https://github.com/firebolt-db/firebolt-kubernetes-operator/compare/firebolt-operator-v0.10.1...firebolt-operator-v0.10.2) (2026-08-28)


### Bug Fixes

* restart metadata after external credential updates ([#183](https://github.com/firebolt-db/firebolt-kubernetes-operator/issues/183)) ([#183](https://github.com/firebolt-db/firebolt-kubernetes-operator/issues/183)) ([73c1d33](https://github.com/firebolt-db/firebolt-kubernetes-operator/commit/73c1d3388c6cd55c739e7d7971c8fce2691c89f7))

## [0.10.1](https://github.com/firebolt-db/firebolt-kubernetes-operator/compare/firebolt-operator-v0.10.0...firebolt-operator-v0.10.1) (2026-08-28)


### Bug Fixes

* **controller:** pin internal postgres image by multi-arch digest (FB-2544) ([#171](https://github.com/firebolt-db/firebolt-kubernetes-operator/issues/171)) ([f3311d4](https://github.com/firebolt-db/firebolt-kubernetes-operator/commit/f3311d46e4972c6d01c4b1f14f04318988ab5761))

## [0.10.0](https://github.com/firebolt-db/firebolt-kubernetes-operator/compare/firebolt-operator-v0.9.0...firebolt-operator-v0.10.0) (2026-08-25)


### Features

* **api:** add namespaced FireboltEnginePreset CRD (FB-3340) ([#167](https://github.com/firebolt-db/firebolt-kubernetes-operator/issues/167)) ([8755d70](https://github.com/firebolt-db/firebolt-kubernetes-operator/commit/8755d70bfc2790a548c27b9212df67d983d82bcb))

## [0.9.0](https://github.com/firebolt-db/firebolt-kubernetes-operator/compare/firebolt-operator-v0.8.3...firebolt-operator-v0.9.0) (2026-08-25)


### Features

* **api:** report observed ready replicas on FireboltEngine status (FB-3263) ([#159](https://github.com/firebolt-db/firebolt-kubernetes-operator/issues/159)) ([cc89cb1](https://github.com/firebolt-db/firebolt-kubernetes-operator/commit/cc89cb127eb500ae2549379926355fd41cdb1a54))


### Dependencies

* **deps:** bump github.com/onsi/ginkgo/v2 from 2.32.0 to 2.32.1 in the ginkgo-gomega group ([#164](https://github.com/firebolt-db/firebolt-kubernetes-operator/issues/164)) ([c7f3c5f](https://github.com/firebolt-db/firebolt-kubernetes-operator/commit/c7f3c5f9036c3062e3d69665db5e2f6101d0d584))
* **deps:** bump golang from 1.26.5 to 1.26.6 ([#165](https://github.com/firebolt-db/firebolt-kubernetes-operator/issues/165)) ([f810634](https://github.com/firebolt-db/firebolt-kubernetes-operator/commit/f810634b3367ef55cde03884d523842d706b3374))

## [0.8.3](https://github.com/firebolt-db/firebolt-kubernetes-operator/compare/firebolt-operator-v0.8.2...firebolt-operator-v0.8.3) (2026-08-24)


### Bug Fixes

* **gateway:** resolve engine authorities without DNS search-domain expansion (FB-3287) ([c7d39bb](https://github.com/firebolt-db/firebolt-kubernetes-operator/commit/c7d39bb62ce77d5a6d07bc14095693f97eaeaa30))

## [0.8.2](https://github.com/firebolt-db/firebolt-kubernetes-operator/compare/firebolt-operator-v0.8.1...firebolt-operator-v0.8.2) (2026-08-17)


### Bug Fixes

* **metrics:** align reconciliation timestamps and documentation (FB-3054) ([c40f3d6](https://github.com/firebolt-db/firebolt-kubernetes-operator/commit/c40f3d6248ac537ec60d1266b95a835773064eff))


### Dependencies

* **deps:** bump engine/metadata to 5.0.0-pre.0.20260815074041.524de236b514 ([f06d70b](https://github.com/firebolt-db/firebolt-kubernetes-operator/commit/f06d70b3862e922be3afbf1c3b2208a447fb47b8))

## [0.8.1](https://github.com/firebolt-db/firebolt-kubernetes-operator/compare/firebolt-operator-v0.8.0...firebolt-operator-v0.8.1) (2026-08-14)


### Bug Fixes

* **api:** let sidecars and init containers mount non-Secret operator volumes (FB-3075) ([9038f4f](https://github.com/firebolt-db/firebolt-kubernetes-operator/commit/9038f4f3dd04cecccfc9bffde370971bc6357bdb))

## [0.8.0](https://github.com/firebolt-db/firebolt-kubernetes-operator/compare/firebolt-operator-v0.7.1...firebolt-operator-v0.8.0) (2026-08-14)


### Features

* **controller:** add --watch-label-selector to scope cached Firebolt CRs (FB-3039) ([2921fb0](https://github.com/firebolt-db/firebolt-kubernetes-operator/commit/2921fb09cdd95b1c4c68e686f293b46111436c55))

## [0.7.1](https://github.com/firebolt-db/firebolt-kubernetes-operator/compare/firebolt-operator-v0.7.0...firebolt-operator-v0.7.1) (2026-08-13)


### Bug Fixes

* **controller:** anchor the generation floor to the engine's own status (FB-3011) ([c3a5e99](https://github.com/firebolt-db/firebolt-kubernetes-operator/commit/c3a5e991d9d1db4b5b7e31071c9df03eb78321c7))
* **controller:** build the whole keep set from one view of the cluster (FB-3011) ([0fd716c](https://github.com/firebolt-db/firebolt-kubernetes-operator/commit/0fd716cfbab64118c413577cfe25fb6310b4940d))
* **controller:** end the pass when the engine status cannot be read (FB-3011) ([bcde48d](https://github.com/firebolt-db/firebolt-kubernetes-operator/commit/bcde48d86bf2f8300900cbf8da4120e1ce10f7cc))
* **controller:** never sweep a generation newer than the keep set (FB-3011) ([80b9a21](https://github.com/firebolt-db/firebolt-kubernetes-operator/commit/80b9a2155f23c06d24c82d3eb919b095def28ad4))

## [0.7.0](https://github.com/firebolt-db/firebolt-kubernetes-operator/compare/firebolt-operator-v0.6.1...firebolt-operator-v0.7.0) (2026-08-13)


### Features

* add experimental metadata-ng mode (FB-3014) ([7556006](https://github.com/firebolt-db/firebolt-kubernetes-operator/commit/755600618ed6d52a850cd19bbc6493f5f1e95cb8))


### Bug Fixes

* **controller:** defer the sweep so every pass reclaims (FB-3011) ([1499f57](https://github.com/firebolt-db/firebolt-kubernetes-operator/commit/1499f5795067e47ea7c6a3ae2c6e7839540eeb32))
* **controller:** delete only what the engine owns and what nothing serves (FB-3011) ([12e026f](https://github.com/firebolt-db/firebolt-kubernetes-operator/commit/12e026f0715e50db5aad75b30eef3607a0b157ed))
* **controller:** reclaim abandoned generations in every phase (FB-3011) ([60f4675](https://github.com/firebolt-db/firebolt-kubernetes-operator/commit/60f467550b4286b7f7c5deaf37fde660d845ee0f))
* **controller:** report a sweep backlog on read failures and mixed requeues (FB-3011) ([8eb9f30](https://github.com/firebolt-db/firebolt-kubernetes-operator/commit/8eb9f3042b594c0828baa876b0d7c9ca619ea26d))
* **controller:** skip the sweep on a panic unwind, keep immediate requeues (FB-3011) ([215775b](https://github.com/firebolt-db/firebolt-kubernetes-operator/commit/215775b03ff307ea652955c3eaf947cd41fcbdb1))
* **controller:** sweep ahead of the reconcile gates (FB-3011) ([a4878f2](https://github.com/firebolt-db/firebolt-kubernetes-operator/commit/a4878f25ced7242863f0f75cfe6990c0762124c1))

## [0.6.1](https://github.com/firebolt-db/firebolt-kubernetes-operator/compare/firebolt-operator-v0.6.0...firebolt-operator-v0.6.1) (2026-08-12)


### Bug Fixes

* **controller:** preflight gateway CRL secrets without draining (FB-2928) ([#124](https://github.com/firebolt-db/firebolt-kubernetes-operator/issues/124)) ([3ebae32](https://github.com/firebolt-db/firebolt-kubernetes-operator/commit/3ebae327145569e9175a4de3766f69f605cfac68))
* **controller:** refuse HTTP redirects on pod-IP scrape clients (FB-2668) ([#122](https://github.com/firebolt-db/firebolt-kubernetes-operator/issues/122)) ([979ddcd](https://github.com/firebolt-db/firebolt-kubernetes-operator/commit/979ddcd1ddde7f58d66a1fa32c3a12ed1f576cd3))
* **controller:** roll gateway on CRL secret updates (FB-2667) ([#123](https://github.com/firebolt-db/firebolt-kubernetes-operator/issues/123)) ([1866493](https://github.com/firebolt-db/firebolt-kubernetes-operator/commit/1866493c1df0e1464126ac1ee56f8765901b046b))
* **controller:** surface gateway CRL without client CA when webhooks off (FB-2929) ([#126](https://github.com/firebolt-db/firebolt-kubernetes-operator/issues/126)) ([4cb763c](https://github.com/firebolt-db/firebolt-kubernetes-operator/commit/4cb763c0a719e52280029f0711378424c67b1863))
* **metadata:** render dedicated-pensieve config as YAML, not XML (FB-2877) ([#120](https://github.com/firebolt-db/firebolt-kubernetes-operator/issues/120)) ([6fabbb5](https://github.com/firebolt-db/firebolt-kubernetes-operator/commit/6fabbb5fbe94cc19ee88991b6a494c0c32a97873))


### Dependencies

* **deps:** bump github.com/cert-manager/cert-manager from 1.20.3 to 1.21.0 ([#116](https://github.com/firebolt-db/firebolt-kubernetes-operator/issues/116)) ([2ce757d](https://github.com/firebolt-db/firebolt-kubernetes-operator/commit/2ce757d3f4b4d5ee9b7c95b8d6d4ec4bd62a2983))
* **deps:** bump github.com/cert-manager/cert-manager from 1.21.0 to 1.21.1 ([#129](https://github.com/firebolt-db/firebolt-kubernetes-operator/issues/129)) ([b2fd401](https://github.com/firebolt-db/firebolt-kubernetes-operator/commit/b2fd401155fe118980d30bbdd56f0d1796fce379))
* **deps:** bump github.com/go-logr/logr from 1.4.3 to 1.4.4 ([#117](https://github.com/firebolt-db/firebolt-kubernetes-operator/issues/117)) ([d57c786](https://github.com/firebolt-db/firebolt-kubernetes-operator/commit/d57c786789d8f1ed112a54bfb9fc1d41d1900134))
* **deps:** bump github.com/oklog/ulid/v2 from 2.1.1 to 2.1.2 ([#115](https://github.com/firebolt-db/firebolt-kubernetes-operator/issues/115)) ([01469c5](https://github.com/firebolt-db/firebolt-kubernetes-operator/commit/01469c51ecad98ac7aafbe1d9faca7c1d3e27663))
* **deps:** bump github.com/prometheus/client_golang from 1.23.2 to 1.24.1 in the prometheus group across 1 directory ([#114](https://github.com/firebolt-db/firebolt-kubernetes-operator/issues/114)) ([c3abba2](https://github.com/firebolt-db/firebolt-kubernetes-operator/commit/c3abba2c40c572c1547c1a2ca316d8dc596226f9))
* **deps:** bump engine/metadata to 5.0.0-pre.0.20260803130231.8ec167d19785 ([40df5e3](https://github.com/firebolt-db/firebolt-kubernetes-operator/commit/40df5e311bb2df4a888e581037c4a8e2e3b39898))
* **deps:** bump engine/metadata to 5.0.0-pre.0.20260808171517.d7585f66d216 ([#127](https://github.com/firebolt-db/firebolt-kubernetes-operator/issues/127)) ([2a67b1f](https://github.com/firebolt-db/firebolt-kubernetes-operator/commit/2a67b1f1c71de2473ff796f41a6b9e7a2f2553fa))
* **deps:** bump the kubernetes group across 1 directory with 4 updates ([#113](https://github.com/firebolt-db/firebolt-kubernetes-operator/issues/113)) ([7a2a42c](https://github.com/firebolt-db/firebolt-kubernetes-operator/commit/7a2a42c8a494abe359e5f2b0092163a8c5953994))

## [0.6.0](https://github.com/firebolt-db/firebolt-kubernetes-operator/compare/firebolt-operator-v0.5.1...firebolt-operator-v0.6.0) (2026-07-28)


### Features

* **cmd:** run the wake agent as a manager subcommand (FB-2553) ([36e8973](https://github.com/firebolt-db/firebolt-kubernetes-operator/commit/36e8973d2316d27e0ab9882d95170582dde7080d))
* **controller:** wake stopped engines from gateway demand (FB-2553) ([7439de9](https://github.com/firebolt-db/firebolt-kubernetes-operator/commit/7439de9f5766f88be58ca2e7bd7cf8bafa39e855))
* **gateway:** add a read-only wake agent for stopped-engine queries (FB-2553) ([5699b28](https://github.com/firebolt-db/firebolt-kubernetes-operator/commit/5699b287b5980273833337277cea6675038656d0))


### Bug Fixes

* **controller:** say wake-on-zero is off with a user gateway ServiceAccount (FB-2553) ([6134029](https://github.com/firebolt-db/firebolt-kubernetes-operator/commit/613402994723426b193ad343f4babc19b784c57b))
* **formal:** give mktemp a template so the mutant check runs on macOS (FB-2582) ([6c433c5](https://github.com/firebolt-db/firebolt-kubernetes-operator/commit/6c433c5e38766a04051a90eb5730a9905f8fb8a5))
* **formal:** never leave a mutant applied when the check aborts (FB-2582) ([db6a74e](https://github.com/firebolt-db/firebolt-kubernetes-operator/commit/db6a74efee32cfda63fed3431e601206bba95071))
* **formal:** pin the cleaning mutant by hazard, not by sort order (FB-2583) ([40772e2](https://github.com/firebolt-db/firebolt-kubernetes-operator/commit/40772e22cb70a7ef1599337049a3f4790f7557b8))
* **formal:** stop re-downloading tla2tools on every formal target (FB-2609) ([8ffcc06](https://github.com/firebolt-db/firebolt-kubernetes-operator/commit/8ffcc066cac4895663d11efd0d871977581b31db))
* **gateway:** bound the demand tracker at a hard engine-name cap (FB-2553) ([e83154e](https://github.com/firebolt-db/firebolt-kubernetes-operator/commit/e83154e147f716092c14e12b1a9ae812f1cd0396))
* **gateway:** key waiter release on channel identity, not engine name (FB-2553) ([340706f](https://github.com/firebolt-db/firebolt-kubernetes-operator/commit/340706f53e55d36f031157f646ba5ea3a66b8886))
* **gateway:** stop telling users to grant engine write RBAC (FB-2553) ([6390984](https://github.com/firebolt-db/firebolt-kubernetes-operator/commit/63909842088aeed3c223b587249dda697b95894d))
* **gateway:** stop the wake agent from being able to take the gateway down (FB-2553) ([134b27c](https://github.com/firebolt-db/firebolt-kubernetes-operator/commit/134b27c6169a870f4206d2c776158f14fd314666))

## [0.5.1](https://github.com/firebolt-db/firebolt-kubernetes-operator/compare/firebolt-operator-v0.5.0...firebolt-operator-v0.5.1) (2026-07-27)


### Bug Fixes

* **security:** harden auth & TLS secret, certificate, and admission guards (FB-896) ([#89](https://github.com/firebolt-db/firebolt-kubernetes-operator/issues/89)) ([e7794ee](https://github.com/firebolt-db/firebolt-kubernetes-operator/commit/e7794ee489ec149d686c0fbdf768422cf3927e80))


### Dependencies

* **deps:** bump github.com/google/cel-go from 0.26.0 to 0.29.0 ([#88](https://github.com/firebolt-db/firebolt-kubernetes-operator/issues/88)) ([6e5040d](https://github.com/firebolt-db/firebolt-kubernetes-operator/commit/6e5040d5ea74a07c853a766caeb4ae0812e97862))

## [0.5.0](https://github.com/firebolt-db/firebolt-kubernetes-operator/compare/firebolt-operator-v0.4.1...firebolt-operator-v0.5.0) (2026-07-27)


### Features

* **api:** add spec.auth and spec.tls to FireboltInstance with validation and RBAC (FB-896) ([59f792b](https://github.com/firebolt-db/firebolt-kubernetes-operator/commit/59f792b43c2dd2b59c3be11a9310f392d046dad0))
* **controller:** provision auth, TLS, and coordinated signing-key rotation (FB-896) ([63d000a](https://github.com/firebolt-db/firebolt-kubernetes-operator/commit/63d000aced7d64273dab54bd68b2aa36029caa81))


### Bug Fixes

* **cli:** derive the port-forward scheme from observed TLS state (FB-896) ([9e8a5a3](https://github.com/firebolt-db/firebolt-kubernetes-operator/commit/9e8a5a3a0476506a301a785e16c7a63ece81f4e8))
* **controller:** disable service account token automount on postgres (FB-2516) ([e0ad19e](https://github.com/firebolt-db/firebolt-kubernetes-operator/commit/e0ad19eeb7824b5600749cbbbfd804f53a4193f7))
* **gateway:** offer every engine-certificate curve on the upstream TLS context (FB-896) ([e5d36e3](https://github.com/firebolt-db/firebolt-kubernetes-operator/commit/e5d36e32bb3b32c3c370752f406a235af32e9acd))


### Dependencies

* **deps:** bump golang from 1.26.4 to 1.26.5 ([#85](https://github.com/firebolt-db/firebolt-kubernetes-operator/issues/85)) ([75f008e](https://github.com/firebolt-db/firebolt-kubernetes-operator/commit/75f008e15aecd6f880d8bcbbcdcce3356166046f))
* **deps:** bump engine/metadata to 5.0.1-0.20260727005216.d09b51086f14 ([96d5881](https://github.com/firebolt-db/firebolt-kubernetes-operator/commit/96d58814a48268778ca207ff6e9b1fced7a0c9ae))

## [0.4.1](https://github.com/firebolt-db/firebolt-kubernetes-operator/compare/firebolt-operator-v0.4.0...firebolt-operator-v0.4.1) (2026-07-21)


### Bug Fixes

* **controller:** stop injecting core mode env (FB-1860) ([#74](https://github.com/firebolt-db/firebolt-kubernetes-operator/issues/74)) ([7f912e6](https://github.com/firebolt-db/firebolt-kubernetes-operator/commit/7f912e68e9678795d3e9bcf7192cc1653713acbb))

## [0.4.0](https://github.com/firebolt-db/firebolt-kubernetes-operator/compare/firebolt-operator-v0.3.2...firebolt-operator-v0.4.0) (2026-07-20)


### Features

* add anonymous Scarf usage telemetry (FB-1354) ([86ac31b](https://github.com/firebolt-db/firebolt-kubernetes-operator/commit/86ac31bb83f8c58cc338274149d17ee3a4c3aac8))
* couple telemetry opt-out to default image routing (FB-1354) ([3d78f21](https://github.com/firebolt-db/firebolt-kubernetes-operator/commit/3d78f218a2cb035917a961e5dd41164c2d5e2ac5))
* route public operator and engine pulls through Scarf (FB-1354) ([3b2a64f](https://github.com/firebolt-db/firebolt-kubernetes-operator/commit/3b2a64f50619ae2ed5707737322e16aafc33bee7))


### Bug Fixes

* address telemetry scheduling and Kind routing review (FB-1354) ([abdc68b](https://github.com/firebolt-db/firebolt-kubernetes-operator/commit/abdc68bca137f723842240dfb4efa68157369310))
* **controller:** render the GC config keys the metadata server actually reads (FB-2259) ([#65](https://github.com/firebolt-db/firebolt-kubernetes-operator/issues/65)) ([8e7c9f1](https://github.com/firebolt-db/firebolt-kubernetes-operator/commit/8e7c9f15f72fb7f7e93c221ae2cb45fc3209c003))

## [0.3.2](https://github.com/firebolt-db/firebolt-kubernetes-operator/compare/firebolt-operator-v0.3.1...firebolt-operator-v0.3.2) (2026-07-14)


### Bug Fixes

* **ci:** harden sync-chart-appversion against main push races (FB-2030) ([6ae5003](https://github.com/firebolt-db/firebolt-kubernetes-operator/commit/6ae5003d826a623eef22981adfeecc9945f85be7))
* **controller:** add readiness probe to the engine-web UI sidecar (FB-2175) ([805e789](https://github.com/firebolt-db/firebolt-kubernetes-operator/commit/805e789fd8a78d4196f19e0494accffc6334d0fb))
* **controller:** normalize probe API-server defaults in container drift comparison (FB-2175) ([93cbdc5](https://github.com/firebolt-db/firebolt-kubernetes-operator/commit/93cbdc569615ff3524c3e5c5ee799bba94720527))

## [0.3.1](https://github.com/firebolt-db/firebolt-kubernetes-operator/compare/firebolt-operator-v0.3.0...firebolt-operator-v0.3.1) (2026-07-14)


### Bug Fixes

* **controller:** follow Kubernetes tag-based image pull-policy defaults (FB-2172) ([00900e5](https://github.com/firebolt-db/firebolt-kubernetes-operator/commit/00900e509ae4ba4d20ae898b57021a7d92facee5))

## [0.3.0](https://github.com/firebolt-db/firebolt-kubernetes-operator/compare/firebolt-operator-v0.2.1...firebolt-operator-v0.3.0) (2026-07-13)


### ⚠ BREAKING CHANGES

* **storage:** the generated config requires a post-FB-1684 engine (engine #23716). The operator ships version-matched with the engine, so this is the release boundary rather than an in-place break.

### Features

* **storage:** emit FB-1684 managed-table storage schema in kubectl-firebolt and the builder (FB-1684) ([2c031e9](https://github.com/firebolt-db/firebolt-kubernetes-operator/commit/2c031e985e65b2ee4fa66c5c7826a086cce6a60a))


### Dependencies

* **deps:** bump golang.org/x/net from 0.53.0 to 0.55.0 ([#43](https://github.com/firebolt-db/firebolt-kubernetes-operator/issues/43)) ([bb7ca12](https://github.com/firebolt-db/firebolt-kubernetes-operator/commit/bb7ca1238b09bf9c2406fbafc34de56d090deeee))
* **deps:** bump engine/metadata to 5.0.1-0.20260709071413.53735f172429 ([41d5fba](https://github.com/firebolt-db/firebolt-kubernetes-operator/commit/41d5fbad51a81ccf7a46ddcd4f08279fe7ef126a))
* **deps:** bump engine/metadata to 5.0.1-0.20260713060957.513515666721 ([#49](https://github.com/firebolt-db/firebolt-kubernetes-operator/issues/49)) ([64e14f3](https://github.com/firebolt-db/firebolt-kubernetes-operator/commit/64e14f34ba9ee05e7c8c16c02f9de5bf3e059d69))
* **deps:** bump the ginkgo-gomega group across 1 directory with 2 updates ([#41](https://github.com/firebolt-db/firebolt-kubernetes-operator/issues/41)) ([6c9b2c8](https://github.com/firebolt-db/firebolt-kubernetes-operator/commit/6c9b2c881124fe4a5d29d8850c268304ee7b12e7))

## [0.2.1](https://github.com/firebolt-db/firebolt-kubernetes-operator/compare/firebolt-operator-v0.2.0...firebolt-operator-v0.2.1) (2026-06-24)


### Dependencies

* **deps:** bump github.com/onsi/ginkgo/v2 from 2.29.0 to 2.31.0 ([#21](https://github.com/firebolt-db/firebolt-kubernetes-operator/issues/21)) ([3c59616](https://github.com/firebolt-db/firebolt-kubernetes-operator/commit/3c59616d9b4aa8f119c3948392284acb39c13ee9))
* **deps:** bump github.com/onsi/gomega from 1.41.0 to 1.42.0 ([#19](https://github.com/firebolt-db/firebolt-kubernetes-operator/issues/19)) ([dec29e6](https://github.com/firebolt-db/firebolt-kubernetes-operator/commit/dec29e64f3547083df762e9a27c246ad8519c2b7))
* **deps:** bump k8s.io/api from 0.36.1 to 0.36.2 ([#20](https://github.com/firebolt-db/firebolt-kubernetes-operator/issues/20)) ([bc15667](https://github.com/firebolt-db/firebolt-kubernetes-operator/commit/bc15667a97851e7e86d4a5b7778019f68626b386))
* **deps:** bump k8s.io/apiextensions-apiserver from 0.36.1 to 0.36.2 ([#17](https://github.com/firebolt-db/firebolt-kubernetes-operator/issues/17)) ([50781ca](https://github.com/firebolt-db/firebolt-kubernetes-operator/commit/50781cac6213e54da0497d0eb3e31e0cbaee3cd2))
* **deps:** bump k8s.io/apimachinery from 0.36.1 to 0.36.2 ([#18](https://github.com/firebolt-db/firebolt-kubernetes-operator/issues/18)) ([a519183](https://github.com/firebolt-db/firebolt-kubernetes-operator/commit/a51918309bed3a23c031d3a716882e15b2f33af6))
* **deps:** bump k8s.io/client-go from 0.36.1 to 0.36.2 ([#16](https://github.com/firebolt-db/firebolt-kubernetes-operator/issues/16)) ([01535d1](https://github.com/firebolt-db/firebolt-kubernetes-operator/commit/01535d1a5b159499ecc04e557dfeb654b4cce564))

## [0.2.0](https://github.com/firebolt-db/firebolt-kubernetes-operator/compare/firebolt-operator-v0.1.1...firebolt-operator-v0.2.0) (2026-06-22)


### ⚠ BREAKING CHANGES

* **controller:** align with engine FHS image layout (FB-1733) ([22cd3d2](https://github.com/firebolt-db/firebolt-kubernetes-operator/commit/22cd3d2d694390352c1ea7bad42e31c4c5c5ba9e))

## [0.1.0](https://github.com/firebolt-db/firebolt-kubernetes-operator/compare/v0.0.9...v0.1.0) (2026-06-12)

### Features

* set new version ([#9](https://github.com/firebolt-db/firebolt-kubernetes-operator/issues/9)) ([9b58ce1](https://github.com/firebolt-db/firebolt-kubernetes-operator/commit/9b58ce134691e1ade661a7d680dfec5018bad6db))
