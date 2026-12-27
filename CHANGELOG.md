# Changelog

## [1.6.3](https://github.com/papierleicht/papierleicht-app/compare/v1.6.2...v1.6.3) (2026-12-27)


### Bug Fixes

* **amounts:** read 1.500 as one thousand five hundred everywhere ([#187](https://github.com/papierleicht/papierleicht-app/issues/187)) ([1b8fe12](https://github.com/papierleicht/papierleicht-app/commit/1b8fe129496e7f9f793c6d0806ac4d2f2d321289))
* **banking:** bank directory valid through 2027-03-07 ([2f77f78](https://github.com/papierleicht/papierleicht-app/commit/2f77f780d07b92bcafcb4ecf8f40057548c0d1db))
* **migration:** describe the way from invoiz through WISO MeinBüro ([2f77f78](https://github.com/papierleicht/papierleicht-app/commit/2f77f780d07b92bcafcb4ecf8f40057548c0d1db))
* **pdf:** set a box to tick beside its text in a group ([#192](https://github.com/papierleicht/papierleicht-app/issues/192)) ([7b77f59](https://github.com/papierleicht/papierleicht-app/commit/7b77f590196a3a11fe306955e34b3670d7937d36))
* **tax:** say that the app estimates income and trade tax for the reserve ([2f77f78](https://github.com/papierleicht/papierleicht-app/commit/2f77f780d07b92bcafcb4ecf8f40057548c0d1db))

## [1.6.2](https://github.com/papierleicht/papierleicht-app/compare/v1.6.1...v1.6.2) (2026-12-23)


### Features

* **links:** mark links to the website as coming from the app ([#178](https://github.com/papierleicht/papierleicht-app/issues/178)) ([35f711b](https://github.com/papierleicht/papierleicht-app/commit/35f711b2090bb9d6feee52fde7e6ef81ce5a7eab))
* **linux:** install updates of a DEB or RPM through the package manager ([9ccb8c1](https://github.com/papierleicht/papierleicht-app/commit/9ccb8c19865b444d8f935e5c96a4c44fe313bc0d))
* **linux:** offer DEB and RPM packages with each release ([#182](https://github.com/papierleicht/papierleicht-app/issues/182)) ([608559d](https://github.com/papierleicht/papierleicht-app/commit/608559d6631f885f2fe231a4907b803f378f1560))
* **statistics:** count opened explanations and hints of the check ([#179](https://github.com/papierleicht/papierleicht-app/issues/179)) ([ca422af](https://github.com/papierleicht/papierleicht-app/commit/ca422af0adc3bfc3c54794749b4608da55de01d7))
* **updates:** say when the system asks for the password ([9ccb8c1](https://github.com/papierleicht/papierleicht-app/commit/9ccb8c19865b444d8f935e5c96a4c44fe313bc0d))


### Bug Fixes

* **audit:** file change log receipts under the log they confirm ([7d7354f](https://github.com/papierleicht/papierleicht-app/commit/7d7354f9c6dee01555d0052ebb2f35f16987191d))
* **audit:** leave receipts of an earlier log out of the comparison ([7d7354f](https://github.com/papierleicht/papierleicht-app/commit/7d7354f9c6dee01555d0052ebb2f35f16987191d))
* **eur:** count Umsatzsteuer around New Year by its due date ([#185](https://github.com/papierleicht/papierleicht-app/issues/185)) ([ba355cd](https://github.com/papierleicht/papierleicht-app/commit/ba355cd31ed231a920d409078bec40437ae1aaef))


### docs

* **updates:** release notes for 1.6.2 ([#184](https://github.com/papierleicht/papierleicht-app/issues/184)) ([063e8bc](https://github.com/papierleicht/papierleicht-app/commit/063e8bc5cf5041e805e1a247dc7fa8090f957dcb))

## [1.6.1](https://github.com/papierleicht/papierleicht-app/compare/v1.6.0...v1.6.1) (2026-12-17)


### Bug Fixes

* **audit:** ask for the due receipt when the log is checked by hand ([2cbeb77](https://github.com/papierleicht/papierleicht-app/commit/2cbeb77e6d9c269ca5d7ed269fb3a22163dc62ba))
* **audit:** send the change log receipt right after signing in ([2cbeb77](https://github.com/papierleicht/papierleicht-app/commit/2cbeb77e6d9c269ca5d7ed269fb3a22163dc62ba))
* **core:** set documents with serifs in Crimson Pro instead of Open Sans ([2adb117](https://github.com/papierleicht/papierleicht-app/commit/2adb117154b483671124e1dcd3491396c8112890))
* **settings:** choose the typeface with or without serifs ([2adb117](https://github.com/papierleicht/papierleicht-app/commit/2adb117154b483671124e1dcd3491396c8112890))
* **settings:** update the change log page when a receipt comes ([2cbeb77](https://github.com/papierleicht/papierleicht-app/commit/2cbeb77e6d9c269ca5d7ed269fb3a22163dc62ba))

## [1.6.0](https://github.com/papierleicht/papierleicht-app/compare/v1.5.5...v1.6.0) (2026-12-17)


### Features

* **core:** count goods bought tax-free in another EU country as an acquisition ([#159](https://github.com/papierleicht/papierleicht-app/issues/159)) ([466e06f](https://github.com/papierleicht/papierleicht-app/commit/466e06f0dc01fada9d71d8f0d63c68002751f484))
* **core:** set the documents in Open Sans when the company chooses it ([8f90560](https://github.com/papierleicht/papierleicht-app/commit/8f9056040eaa3f7f5d38cc9cd1741757bd99a71e))
* **invoices:** cancel or correct an invoice in its own window ([#167](https://github.com/papierleicht/papierleicht-app/issues/167)) ([0ed8ea2](https://github.com/papierleicht/papierleicht-app/commit/0ed8ea27ece69defa1cfaeca271984b4d90831cf))
* **invoices:** show only what differs in the invoice editor ([#166](https://github.com/papierleicht/papierleicht-app/issues/166)) ([21535a1](https://github.com/papierleicht/papierleicht-app/commit/21535a19d0c03236fb7982f6e2a4044f57340dbd))
* **quotes:** bill an accepted quote with advances and a remainder ([#168](https://github.com/papierleicht/papierleicht-app/issues/168)) ([51b3dd5](https://github.com/papierleicht/papierleicht-app/commit/51b3dd5d38c6de5e71b515aca8f171b9170fa7b1))
* **settings:** choose the typeface of the documents ([8f90560](https://github.com/papierleicht/papierleicht-app/commit/8f9056040eaa3f7f5d38cc9cd1741757bd99a71e))
* **ui:** explain terms on hover and link them to the lexicon ([#165](https://github.com/papierleicht/papierleicht-app/issues/165)) ([5cf829b](https://github.com/papierleicht/papierleicht-app/commit/5cf829b6edd0f49626a669e0ec89bf264e4dd497))


### Bug Fixes

* **core:** a credit note that only cuts a remainder invoice keeps its advances ([#154](https://github.com/papierleicht/papierleicht-app/issues/154)) ([fde47ae](https://github.com/papierleicht/papierleicht-app/commit/fde47aec45cd26434e0b55f6f75b5fe02cc4c367))
* **core:** split a tax office debit of several taxes ([#158](https://github.com/papierleicht/papierleicht-app/issues/158)) ([af2bc18](https://github.com/papierleicht/papierleicht-app/commit/af2bc18bae7a2307d7545eaecfea7023de76f342))
* **core:** word findings without codes and call the tax case "Reverse Charge" ([#162](https://github.com/papierleicht/papierleicht-app/issues/162)) ([d22910a](https://github.com/papierleicht/papierleicht-app/commit/d22910ac0122d02fc04d867bd6d6a636f4f27ca0))
* **pdf:** break a long note only where the user starts a new line ([#156](https://github.com/papierleicht/papierleicht-app/issues/156)) ([55406d3](https://github.com/papierleicht/papierleicht-app/commit/55406d392c7ae0836d52cba908e77c7e053aea54))
* **ui:** state the rule in hints without paragraphs ([#163](https://github.com/papierleicht/papierleicht-app/issues/163)) ([6b6977d](https://github.com/papierleicht/papierleicht-app/commit/6b6977d3a2e46e65e37ff9b6e117dddd50033fb8))
* **ui:** use one word for each thing ([#164](https://github.com/papierleicht/papierleicht-app/issues/164)) ([1facca4](https://github.com/papierleicht/papierleicht-app/commit/1facca495df6a87d765913be4c1fd80298a969a7))
* **validation:** show missing payment terms once ([86c0d49](https://github.com/papierleicht/papierleicht-app/commit/86c0d49b2eab76240646f82445c57c6286a8f30a))


### Dependencies

* **core:** check ZUGFeRD / Factur-X with the rules of ZUGFeRD 2.6 ([86c0d49](https://github.com/papierleicht/papierleicht-app/commit/86c0d49b2eab76240646f82445c57c6286a8f30a))

## [1.5.5](https://github.com/papierleicht/papierleicht-app/compare/v1.5.4...v1.5.5) (2026-12-13)


### Features

* **core:** let a module report a later change of a purchase price ([#146](https://github.com/papierleicht/papierleicht-app/issues/146)) ([6ac1d24](https://github.com/papierleicht/papierleicht-app/commit/6ac1d24070a8d34fabf8507b72a1dbffcf8f7db7))
* **shell:** let a program refuse releases its license does not cover ([#147](https://github.com/papierleicht/papierleicht-app/issues/147)) ([b78adce](https://github.com/papierleicht/papierleicht-app/commit/b78adce7d797315ce7d7d337786ded89662cf82b))
* **updates:** open the update window by itself when a new version is out ([#143](https://github.com/papierleicht/papierleicht-app/issues/143)) ([e30267f](https://github.com/papierleicht/papierleicht-app/commit/e30267f2f25184cfa256ce6261227b33b3677919))


### Bug Fixes

* **core:** lower the margin by the full Skonto or write-off ([#144](https://github.com/papierleicht/papierleicht-app/issues/144)) ([75de032](https://github.com/papierleicht/papierleicht-app/commit/75de032706651bcdaba35133547c84da2c2a369e))
* **core:** show a finding the rules report twice only once ([#150](https://github.com/papierleicht/papierleicht-app/issues/150)) ([c1858b0](https://github.com/papierleicht/papierleicht-app/commit/c1858b02d825c26dd4f2f15942e15f19b7bfcbe2))
* **core:** tax only the margin left in the Anlage EÜR after a Skonto ([#145](https://github.com/papierleicht/papierleicht-app/issues/145)) ([43d63e3](https://github.com/papierleicht/papierleicht-app/commit/43d63e30bf133377a7bf68318d39801d40912745))


### Dependencies

* **core:** check ZUGFeRD / Factur-X with go-e-rechnung-validator v0.2.0 ([#149](https://github.com/papierleicht/papierleicht-app/issues/149)) ([86f23ec](https://github.com/papierleicht/papierleicht-app/commit/86f23ec7da092b85ea52b086c70131a91de00749))


### docs

* **updates:** release notes for 1.5.5 ([#148](https://github.com/papierleicht/papierleicht-app/issues/148)) ([bf860e6](https://github.com/papierleicht/papierleicht-app/commit/bf860e67781c222844390ce9dc5d7b0309b8b3f5))

## [1.5.4](https://github.com/papierleicht/papierleicht-app/compare/v1.5.3...v1.5.4) (2026-12-08)


### Features

* **invoices:** cancel or correct a remainder invoice with a credit note ([#121](https://github.com/papierleicht/papierleicht-app/issues/121)) ([70b1f8c](https://github.com/papierleicht/papierleicht-app/commit/70b1f8c5072167520ac6e4476fe7c9abefd048f7))


### Bug Fixes

* **audit:** log that the advances are released when their invoice is deleted ([#120](https://github.com/papierleicht/papierleicht-app/issues/120)) ([a9c721c](https://github.com/papierleicht/papierleicht-app/commit/a9c721cb19d5783ebd2cac018622be716fad67f7))
* **community:** stop asking for unread chat messages outside the chat ([#127](https://github.com/papierleicht/papierleicht-app/issues/127)) ([72da709](https://github.com/papierleicht/papierleicht-app/commit/72da709d5258a29b64201c3f0b2ade6ab4007640))
* **invoices:** date the remainder invoice with the day of the supply ([01a8f62](https://github.com/papierleicht/papierleicht-app/commit/01a8f62c7126020925138eda1c4ece0ab990aae8))
* **invoices:** leave the links of modules with the advance invoice ([01a8f62](https://github.com/papierleicht/papierleicht-app/commit/01a8f62c7126020925138eda1c4ece0ab990aae8))
* **invoices:** name the advance invoices a remainder invoice refers to ([#133](https://github.com/papierleicht/papierleicht-app/issues/133)) ([14d5934](https://github.com/papierleicht/papierleicht-app/commit/14d5934078a5a3aa008cb7e28b40c2bc30d3ba8a))
* **invoices:** offer no credit note as a template or recurring invoice ([ebb9ea9](https://github.com/papierleicht/papierleicht-app/commit/ebb9ea944e0abde45329a29827440eb771e7784f))
* **invoices:** point a correction of an invoice in the app to its own action ([2585137](https://github.com/papierleicht/papierleicht-app/commit/2585137ace1d30b58e402bd903db9af08e1df819))
* **invoices:** show a credit note as such in the invoice lists ([#82](https://github.com/papierleicht/papierleicht-app/issues/82)) ([ebb9ea9](https://github.com/papierleicht/papierleicht-app/commit/ebb9ea944e0abde45329a29827440eb771e7784f))
* **invoices:** start the next document for a customer as an invoice ([#129](https://github.com/papierleicht/papierleicht-app/issues/129)) ([171397a](https://github.com/papierleicht/papierleicht-app/commit/171397a71094e241928557ffd71492e0d895c4e2))
* **payments:** clear the error of a payment form when it is cancelled ([#138](https://github.com/papierleicht/papierleicht-app/issues/138)) ([e61b465](https://github.com/papierleicht/papierleicht-app/commit/e61b465fd4c75cc4932abb20bbe8148022686813))
* **payments:** count the cash on advances and their remainder invoice together ([#134](https://github.com/papierleicht/papierleicht-app/issues/134)) ([1014348](https://github.com/papierleicht/papierleicht-app/commit/1014348ed8e7e3665a566e99a715a378b0b4df9f))
* **payments:** enter a payment again on an advance that an invoice took over ([#119](https://github.com/papierleicht/papierleicht-app/issues/119)) ([79acb37](https://github.com/papierleicht/papierleicht-app/commit/79acb37100b18ea9159d7dff48ddede9e98c48c3))
* **payments:** offer no payment on a credit note set off against its invoice ([#137](https://github.com/papierleicht/papierleicht-app/issues/137)) ([37bfa89](https://github.com/papierleicht/papierleicht-app/commit/37bfa896523558895f1ec10a040c3b180cb6db71))
* **payments:** set off a credit note against the invoice it names ([2585137](https://github.com/papierleicht/papierleicht-app/commit/2585137ace1d30b58e402bd903db9af08e1df819))
* **payments:** set off a supplier's credit note against their invoice ([#131](https://github.com/papierleicht/papierleicht-app/issues/131)) ([06fc4ea](https://github.com/papierleicht/papierleicht-app/commit/06fc4ea2edca50c89cf0e74d834ab0a95390c72b))
* **payments:** show a negative correction as money to pay back ([#132](https://github.com/papierleicht/papierleicht-app/issues/132)) ([c569dce](https://github.com/papierleicht/papierleicht-app/commit/c569dce679aeac7fe33f2430d72b2b3816aa426d))
* **reminders:** suggest no reminder for an advance invoice taken over ([#136](https://github.com/papierleicht/papierleicht-app/issues/136)) ([51eb79a](https://github.com/papierleicht/papierleicht-app/commit/51eb79ae1af3bebb3a7f7963cd00997d1295d2cb))


### docs

* **updates:** release notes for 1.5.4 ([#123](https://github.com/papierleicht/papierleicht-app/issues/123)) ([caa4770](https://github.com/papierleicht/papierleicht-app/commit/caa47709f8c35d53014d596e3a6dfed7d7a815fc))

## [1.5.3](https://github.com/papierleicht/papierleicht-app/compare/v1.5.2...v1.5.3) (2026-12-06)


### Features

* **banking:** file and review bank statements in the accounts tab ([#114](https://github.com/papierleicht/papierleicht-app/issues/114)) ([f9f0e83](https://github.com/papierleicht/papierleicht-app/commit/f9f0e83a7fd23c6997fb5a60e8de94a15f2a9723))
* **datev:** show the account totals in the export dialog ([#96](https://github.com/papierleicht/papierleicht-app/issues/96)) ([38b8fc5](https://github.com/papierleicht/papierleicht-app/commit/38b8fc511fb467c20c39a664b80c5b0b0002a019))
* **extension:** read incomes without an invoice through Records ([#99](https://github.com/papierleicht/papierleicht-app/issues/99)) ([f3e7f28](https://github.com/papierleicht/papierleicht-app/commit/f3e7f28942a4b34bf22adcf762d0c14eaf932385))
* **finance:** count payments the bank balance does not show yet ([#97](https://github.com/papierleicht/papierleicht-app/issues/97)) ([3926605](https://github.com/papierleicht/papierleicht-app/commit/3926605eb23ac6cb7e8f239df8373c66d07e65c8))
* **finance:** show cash on hand in "Reicht das Geld?" ([#100](https://github.com/papierleicht/papierleicht-app/issues/100)) ([54d432b](https://github.com/papierleicht/papierleicht-app/commit/54d432b345ebdbcbcb676e9038106d674f750fa4))
* **invoices:** choose the kind of document in a line above the sheet ([#115](https://github.com/papierleicht/papierleicht-app/issues/115)) ([fa5e26f](https://github.com/papierleicht/papierleicht-app/commit/fa5e26fbba56f6eb6426a5dbc69ddd8bef5e6e1f))
* **invoices:** let an invoice take over advance invoices ([#111](https://github.com/papierleicht/papierleicht-app/issues/111)) ([f8faf3b](https://github.com/papierleicht/papierleicht-app/commit/f8faf3bb1228aa98a840596e97567232d554a3ac))
* **invoices:** offer "Rest abrechnen" on an advance invoice ([#113](https://github.com/papierleicht/papierleicht-app/issues/113)) ([f81ebb7](https://github.com/papierleicht/papierleicht-app/commit/f81ebb7940d6c357f1ac0530fce433882619607c))
* **invoices:** put the payments first and the day of the supply into "Rest abrechnen" ([#116](https://github.com/papierleicht/papierleicht-app/issues/116)) ([b3a5ac4](https://github.com/papierleicht/papierleicht-app/commit/b3a5ac4849f9997afb2ad99da48b090d8ec3d573))
* **newsletter:** make the button the consent, without a tick box ([#103](https://github.com/papierleicht/papierleicht-app/issues/103)) ([133fb14](https://github.com/papierleicht/papierleicht-app/commit/133fb1490fe705ee30d931b0cffa4d4e1efd7b27))
* **recurring:** create a recurring invoice from the list ([#109](https://github.com/papierleicht/papierleicht-app/issues/109)) ([aca4937](https://github.com/papierleicht/papierleicht-app/commit/aca4937e8eac43814d524d87331fe3f8f3d58d5d))
* **taxes:** add the arithmetic for final and remainder invoices ([#110](https://github.com/papierleicht/papierleicht-app/issues/110)) ([0e406ac](https://github.com/papierleicht/papierleicht-app/commit/0e406ac0ef34b4538acc8bba9044c3c0b7d110c1))
* **taxes:** count final and remainder invoices once in every evaluation ([#112](https://github.com/papierleicht/papierleicht-app/issues/112)) ([2094bdf](https://github.com/papierleicht/papierleicht-app/commit/2094bdf6a85cd848eeaf35fcc73c201310beb9a5))
* **updates:** offer the free month of Plus in the window after an update ([#102](https://github.com/papierleicht/papierleicht-app/issues/102)) ([5490617](https://github.com/papierleicht/papierleicht-app/commit/5490617f1a314061a3af8cb2dee201eca8c9a3c9))


### Bug Fixes

* **demo:** name the open rest in the reminder of the demo ([#107](https://github.com/papierleicht/papierleicht-app/issues/107)) ([297e38e](https://github.com/papierleicht/papierleicht-app/commit/297e38e0c218d4fb8f81bc7156b03df50398feab))
* **invoices:** call the correction "Stornieren oder korrigieren" ([#108](https://github.com/papierleicht/papierleicht-app/issues/108)) ([cb0ac9b](https://github.com/papierleicht/papierleicht-app/commit/cb0ac9bb98fe3ebc14d2b9deb889457cb5c8bb3d))
* **payments:** link a payment entered by hand to its bank booking ([#101](https://github.com/papierleicht/papierleicht-app/issues/101)) ([da1b818](https://github.com/papierleicht/papierleicht-app/commit/da1b818729a5c8d3c568ad8f8054753db3abbefd))
* **received:** say on the receipt tile that files are checked first ([#105](https://github.com/papierleicht/papierleicht-app/issues/105)) ([4b45e43](https://github.com/papierleicht/papierleicht-app/commit/4b45e43af4f81f0daf98d4e1e4108263ee1214a4))
* **taxes:** lead from an open advance invoice to the day of supply ([#106](https://github.com/papierleicht/papierleicht-app/issues/106)) ([86c0204](https://github.com/papierleicht/papierleicht-app/commit/86c0204ee59db5b240690f0f6eb0501545871eed))
* **validation:** say which rule failed instead of an aborted check ([#104](https://github.com/papierleicht/papierleicht-app/issues/104)) ([19176eb](https://github.com/papierleicht/papierleicht-app/commit/19176ebc8fe289c8b175288752f4c6a7481c26c1))


### Dependencies

* **ui:** update Lucide to 1.88.0 ([#98](https://github.com/papierleicht/papierleicht-app/issues/98)) ([e4c84bd](https://github.com/papierleicht/papierleicht-app/commit/e4c84bdab28872adf85b58bf2467564bad8639f3))


### docs

* **updates:** release notes for 1.5.3 ([#117](https://github.com/papierleicht/papierleicht-app/issues/117)) ([c9dd1b9](https://github.com/papierleicht/papierleicht-app/commit/c9dd1b9e9de2ece896473b7941b22b3696fd1530))

## [1.5.2](https://github.com/papierleicht/papierleicht-app/compare/v1.5.1...v1.5.2) (2026-12-03)


### Features

* **account:** start the free month of Plus ([#90](https://github.com/papierleicht/papierleicht-app/issues/90)) ([7b6a391](https://github.com/papierleicht/papierleicht-app/commit/7b6a3915b5ab72cd898c1ba114a6487142396377))
* **setup:** offer the free month of Plus ([#91](https://github.com/papierleicht/papierleicht-app/issues/91)) ([08643b4](https://github.com/papierleicht/papierleicht-app/commit/08643b4ee0d326ff68cb62bee7cbe10bbda06c54))


### Bug Fixes

* **preview:** keep the edit frame around its part ([#93](https://github.com/papierleicht/papierleicht-app/issues/93)) ([d08f638](https://github.com/papierleicht/papierleicht-app/commit/d08f638ebacca3d2c65fa679f49c5d98f027779d))


### docs

* **updates:** release notes for 1.5.2 ([#92](https://github.com/papierleicht/papierleicht-app/issues/92)) ([d8badb3](https://github.com/papierleicht/papierleicht-app/commit/d8badb379a89e9f235ac98061a477b85e7226b83))

## [1.5.1](https://github.com/papierleicht/papierleicht-app/compare/v1.5.0...v1.5.1) (2026-12-03)


### Features

* **update:** install a downloaded app on Windows with shortcuts ([#86](https://github.com/papierleicht/papierleicht-app/issues/86)) ([6063b69](https://github.com/papierleicht/papierleicht-app/commit/6063b699459afeb2a66017235afc17b2384a7873))


### Bug Fixes

* **update:** restart the moved app on Windows without PowerShell ([#84](https://github.com/papierleicht/papierleicht-app/issues/84)) ([bfaafbd](https://github.com/papierleicht/papierleicht-app/commit/bfaafbdc2b5677a0b5fd2ee01566855347fe49a6))


### docs

* **updates:** release notes for 1.5.1 ([#88](https://github.com/papierleicht/papierleicht-app/issues/88)) ([0fd72d3](https://github.com/papierleicht/papierleicht-app/commit/0fd72d3ec8711e018f155afdd6826590ced44843))

## [1.5.0](https://github.com/papierleicht/papierleicht-app/compare/v1.4.1...v1.5.0) (2026-12-02)


### Features

* **finance:** estimate the income tax reserve by the tariff ([#70](https://github.com/papierleicht/papierleicht-app/issues/70)) ([8614ca3](https://github.com/papierleicht/papierleicht-app/commit/8614ca372692670d771b5b53b7d1413cb8a48f4d))
* **finance:** set aside for the trade tax of a trade ([#71](https://github.com/papierleicht/papierleicht-app/issues/71)) ([91502b2](https://github.com/papierleicht/papierleicht-app/commit/91502b27d045423db350677a0a6f0741c7c4abef))
* **invoices:** bill recurring invoices weekly, every 2 or 4 weeks, every 2 months ([#61](https://github.com/papierleicht/papierleicht-app/issues/61)) ([4c5a279](https://github.com/papierleicht/papierleicht-app/commit/4c5a279467c1f119545c7a04edc7fb0dde5f17d1))
* **invoices:** check the USt-IdNr. of a customer by country ([#60](https://github.com/papierleicht/papierleicht-app/issues/60)) ([ec26ec0](https://github.com/papierleicht/papierleicht-app/commit/ec26ec016e383fb2c9cd6ce48062b16367fb8a56))
* **mail:** connect the mailbox step by step ([#63](https://github.com/papierleicht/papierleicht-app/issues/63)) ([b6da0c5](https://github.com/papierleicht/papierleicht-app/commit/b6da0c5ba1ab90865ae317b5f59a16c06d0ce557))
* **payments:** settle the rest of an invoice with a Skonto or a write-off ([#77](https://github.com/papierleicht/papierleicht-app/issues/77)) ([804d81d](https://github.com/papierleicht/papierleicht-app/commit/804d81d742f5727deace7cd4542bee7ef2e657ea))
* **payments:** take a Skonto on a received invoice ([#78](https://github.com/papierleicht/papierleicht-app/issues/78)) ([f01f955](https://github.com/papierleicht/papierleicht-app/commit/f01f955f9fe4c8f964e3e6732c3766ab2da9afe0))
* **pdf:** offer three designs for invoices with a live preview ([#62](https://github.com/papierleicht/papierleicht-app/issues/62)) ([86893cb](https://github.com/papierleicht/papierleicht-app/commit/86893cbfa7c8eb1503eb26e2fa412782a65aa491))
* **setup:** ask one question per page in everyday words ([#64](https://github.com/papierleicht/papierleicht-app/issues/64)) ([bae604c](https://github.com/papierleicht/papierleicht-app/commit/bae604c985db8e5f223c69625cd1853183094f8a))
* **setup:** start the setup from an e-invoice written before ([#75](https://github.com/papierleicht/papierleicht-app/issues/75)) ([b0fb8d8](https://github.com/papierleicht/papierleicht-app/commit/b0fb8d87cf20cd12f95833585090b2604fc27fba))
* **shops:** show whether an own shop sent the invoice to the customer ([#49](https://github.com/papierleicht/papierleicht-app/issues/49)) ([0fb7c07](https://github.com/papierleicht/papierleicht-app/commit/0fb7c070017e14df96433fc6c1721d6dc8dcb7b4))
* **taxes:** count the daily flat rate for working at home ([#76](https://github.com/papierleicht/papierleicht-app/issues/76)) ([f333b6f](https://github.com/papierleicht/papierleicht-app/commit/f333b6f3daf1196b673d21bff6d3d862b869e4c2))


### Bug Fixes

* **community:** switch listing filters without flicker ([#72](https://github.com/papierleicht/papierleicht-app/issues/72)) ([1842c3e](https://github.com/papierleicht/papierleicht-app/commit/1842c3ea406c87597048f702216049e6c495e4ec))
* **datev:** book small-business revenue on the account of the current chart ([#59](https://github.com/papierleicht/papierleicht-app/issues/59)) ([fb0f44e](https://github.com/papierleicht/papierleicht-app/commit/fb0f44e4efe29265f6eec7a18d2f25518763d9ac))
* **finance:** count the depreciation of purchases in the result of the overview ([#57](https://github.com/papierleicht/papierleicht-app/issues/57)) ([3008f2b](https://github.com/papierleicht/papierleicht-app/commit/3008f2b038515f1383c493da634954c7cc54b6b5))
* **finance:** keep the income tax reserve of earlier years until their tax is paid ([#69](https://github.com/papierleicht/papierleicht-app/issues/69)) ([89dfc64](https://github.com/papierleicht/papierleicht-app/commit/89dfc646eb2a28470606b12993d64e7fcdb856cc))
* **invoices:** keep an invoice whose shop holds it ([#65](https://github.com/papierleicht/papierleicht-app/issues/65)) ([2d275ad](https://github.com/papierleicht/papierleicht-app/commit/2d275adbf52e144e9f253c0a2201b8adc304d9da))
* **invoices:** name a written-off or offset invoice in its badge ([#79](https://github.com/papierleicht/papierleicht-app/issues/79)) ([9a6f114](https://github.com/papierleicht/papierleicht-app/commit/9a6f114a115e9765f37ddc9ea35d55061c986456))
* **invoices:** stop asking small businesses for the date of supply ([#68](https://github.com/papierleicht/papierleicht-app/issues/68)) ([c66ac12](https://github.com/papierleicht/papierleicht-app/commit/c66ac1205480d363d76e3fb2f165e4b62bece7c6))
* **pdf:** set invoices in one typeface with two weights ([#52](https://github.com/papierleicht/papierleicht-app/issues/52)) ([39bd52f](https://github.com/papierleicht/papierleicht-app/commit/39bd52fec596c72a79dde9ec257e0fef934aa3e8))
* **settings:** lay the settings out like the other pages ([#74](https://github.com/papierleicht/papierleicht-app/issues/74)) ([5561f6f](https://github.com/papierleicht/papierleicht-app/commit/5561f6f8aa3aa0764b7b304aec33227253ead2d3))
* **taxes:** name the open Voranmeldung of a past year ([#58](https://github.com/papierleicht/papierleicht-app/issues/58)) ([7d6b981](https://github.com/papierleicht/papierleicht-app/commit/7d6b981bec1626fc5a64779e35ef752f5d9135df))
* **ui:** draw radio buttons round and in the accent colour ([#73](https://github.com/papierleicht/papierleicht-app/issues/73)) ([43bec3d](https://github.com/papierleicht/papierleicht-app/commit/43bec3d8757c1eda608a9cb26761696da796714b))
* **ui:** explain what Plus confirms and what reaches the server ([#50](https://github.com/papierleicht/papierleicht-app/issues/50)) ([c71b477](https://github.com/papierleicht/papierleicht-app/commit/c71b47708ee95d58baf748f5047cee66250c5424))
* **ui:** keep the window from scrolling next to its content ([#54](https://github.com/papierleicht/papierleicht-app/issues/54)) ([ad14b8a](https://github.com/papierleicht/papierleicht-app/commit/ad14b8ac0bb0b980c0216addd21c68dffc603466))
* **ui:** lead from the settings back to the open invoice or quote ([#51](https://github.com/papierleicht/papierleicht-app/issues/51)) ([080be29](https://github.com/papierleicht/papierleicht-app/commit/080be29a7c55ecca7b36c7fa5598fb453da36a5c))
* **ui:** open an invoice at its top ([#56](https://github.com/papierleicht/papierleicht-app/issues/56)) ([59cbff3](https://github.com/papierleicht/papierleicht-app/commit/59cbff36a3cbf936f6939ab78a0e006b7326819f))
* **ui:** say in everyday words what SEPA and a tax number are ([#55](https://github.com/papierleicht/papierleicht-app/issues/55)) ([3768df1](https://github.com/papierleicht/papierleicht-app/commit/3768df1fb7282edff978a68d076e2121bc1a7e10))
* **ui:** say the same about Plus in the setup and the example invoice ([#67](https://github.com/papierleicht/papierleicht-app/issues/67)) ([08c0abc](https://github.com/papierleicht/papierleicht-app/commit/08c0abcfad4d39540c1b67f03cc5cb53b00e4b3b))
* **ui:** show issued invoices as the PDF they were issued as ([#53](https://github.com/papierleicht/papierleicht-app/issues/53)) ([392bc87](https://github.com/papierleicht/papierleicht-app/commit/392bc8760ee8fe9634bbba6eb8ddd209919963f5))


### Dependencies

* **go:** update the PDF libraries, SQLite and golang.org/x ([#47](https://github.com/papierleicht/papierleicht-app/issues/47)) ([9b31b39](https://github.com/papierleicht/papierleicht-app/commit/9b31b39a998a5b1579bff5182995e7129bebc9ab))
* **ui:** update Svelte, Lucide and Prettier ([#48](https://github.com/papierleicht/papierleicht-app/issues/48)) ([e2b677f](https://github.com/papierleicht/papierleicht-app/commit/e2b677fdd62436a251b0618eff89ca074a8535fe))

## [1.4.1](https://github.com/papierleicht/papierleicht-app/compare/v1.4.0...v1.4.1) (2026-11-30)


### Bug Fixes

* **expenses:** ask small businesses to check only documents that matter ([12e4350](https://github.com/papierleicht/papierleicht-app/commit/12e4350663ab8b9dab10d46898c3c6b0edb07b57))
* **finance:** ask only once for a missing balance ([89b6b1e](https://github.com/papierleicht/papierleicht-app/commit/89b6b1e4294fe3ed9316ab97470344977db9ac27))
* **finance:** show purchases written off over years as a note ([89b6b1e](https://github.com/papierleicht/papierleicht-app/commit/89b6b1e4294fe3ed9316ab97470344977db9ac27))
* **invoices:** show the payment QR switch only where a code can exist ([#43](https://github.com/papierleicht/papierleicht-app/issues/43)) ([6bcdb18](https://github.com/papierleicht/papierleicht-app/commit/6bcdb1813693bdf629eededb867399aa68df3a8c))
* **taxes:** ask small businesses for the Voranmeldung only once it matters ([12e4350](https://github.com/papierleicht/papierleicht-app/commit/12e4350663ab8b9dab10d46898c3c6b0edb07b57))
* **taxes:** count unpaid advance invoices once the supply is made ([#37](https://github.com/papierleicht/papierleicht-app/issues/37)) ([1d7022e](https://github.com/papierleicht/papierleicht-app/commit/1d7022ee344640cd8a3c17d07c29316ef277f435))
* **taxes:** no second scrollbar beside the values of a tax task ([#44](https://github.com/papierleicht/papierleicht-app/issues/44)) ([fd453c5](https://github.com/papierleicht/papierleicht-app/commit/fd453c5ea4a710ac654f917e984c31a042dca77d))
* **ui:** leave the trade tax out for freelancers ([1377ee9](https://github.com/papierleicht/papierleicht-app/commit/1377ee90f475fe5b95e27be41ee4feb1975ae95d))
* **ui:** let small businesses change the prefilled rate of 0 % ([#38](https://github.com/papierleicht/papierleicht-app/issues/38)) ([d54c1a9](https://github.com/papierleicht/papierleicht-app/commit/d54c1a9bc3ee989f80406821e31c0f65810fefe0))
* **ui:** speak of data for the tax advisor where one files the taxes ([1377ee9](https://github.com/papierleicht/papierleicht-app/commit/1377ee90f475fe5b95e27be41ee4feb1975ae95d))
* **ui:** warn small businesses before they issue an invoice with tax ([#39](https://github.com/papierleicht/papierleicht-app/issues/39)) ([64c4f85](https://github.com/papierleicht/papierleicht-app/commit/64c4f85417024f1f252774f3207505a3c8b7d530))

## [1.4.0](https://github.com/papierleicht/papierleicht-app/compare/v1.3.0...v1.4.0) (2026-11-30)


### Features

* **banking:** keep one journal and record money without an invoice ([#32](https://github.com/papierleicht/papierleicht-app/issues/32)) ([22be408](https://github.com/papierleicht/papierleicht-app/commit/22be408f04a3ec6ec0918874fe84390c14a0052e))
* **expenses:** add every document with one button and prove entries by themselves ([22be408](https://github.com/papierleicht/papierleicht-app/commit/22be408f04a3ec6ec0918874fe84390c14a0052e))
* **incomes:** record money without an invoice, with its proof ([22be408](https://github.com/papierleicht/papierleicht-app/commit/22be408f04a3ec6ec0918874fe84390c14a0052e))
* **invoices:** describe each position with attributes such as serial numbers ([22be408](https://github.com/papierleicht/papierleicht-app/commit/22be408f04a3ec6ec0918874fe84390c14a0052e))
* **payments:** record whether a payment was made in cash or settled by offset ([22be408](https://github.com/papierleicht/papierleicht-app/commit/22be408f04a3ec6ec0918874fe84390c14a0052e))
* **reminders:** send a due reminder from the top of the invoice ([22be408](https://github.com/papierleicht/papierleicht-app/commit/22be408f04a3ec6ec0918874fe84390c14a0052e))
* **shops:** connect self-built shops and send issued invoices back ([22be408](https://github.com/papierleicht/papierleicht-app/commit/22be408f04a3ec6ec0918874fe84390c14a0052e))
* **ui:** type and paste dates, and go back with the side button of the mouse ([22be408](https://github.com/papierleicht/papierleicht-app/commit/22be408f04a3ec6ec0918874fe84390c14a0052e))


### Bug Fixes

* **audit:** explain what the check of the change log found ([22be408](https://github.com/papierleicht/papierleicht-app/commit/22be408f04a3ec6ec0918874fe84390c14a0052e))
* **banking:** catch bookings that a CSV file repeats ([22be408](https://github.com/papierleicht/papierleicht-app/commit/22be408f04a3ec6ec0918874fe84390c14a0052e))
* **banking:** settle credit notes with the right sign and count a booking only once ([22be408](https://github.com/papierleicht/papierleicht-app/commit/22be408f04a3ec6ec0918874fe84390c14a0052e))
* **datev:** stop booking cash payments against the bank account ([22be408](https://github.com/papierleicht/papierleicht-app/commit/22be408f04a3ec6ec0918874fe84390c14a0052e))
* **expenses:** delete wrong documents in one step and choose a useful life of one's own ([22be408](https://github.com/papierleicht/papierleicht-app/commit/22be408f04a3ec6ec0918874fe84390c14a0052e))
* **invoices:** show drafts without a stale number in lists ([22be408](https://github.com/papierleicht/papierleicht-app/commit/22be408f04a3ec6ec0918874fe84390c14a0052e))
* **margin:** say when a credit note lowers a price but keeps the purchase price ([22be408](https://github.com/papierleicht/papierleicht-app/commit/22be408f04a3ec6ec0918874fe84390c14a0052e))
* **tax:** count returns, refunds and assets in the right place ([22be408](https://github.com/papierleicht/papierleicht-app/commit/22be408f04a3ec6ec0918874fe84390c14a0052e))

## [1.3.0](https://github.com/papierleicht/papierleicht-app/compare/v1.2.0...v1.3.0) (2026-11-18)


### Features

* **migration:** bring invoices, receipts and customers over from other programs ([#20](https://github.com/papierleicht/papierleicht-app/issues/20)) ([53c0e4a](https://github.com/papierleicht/papierleicht-app/commit/53c0e4a97821a01cf978a41df1615b532c63c41f))
* rename the app to papierleicht ([#19](https://github.com/papierleicht/papierleicht-app/issues/19)) ([33ad723](https://github.com/papierleicht/papierleicht-app/commit/33ad7232fd2679a483f00850f38a41aa17d27916))
* **updates:** ask papierleicht for updates, with one choice for the statistics ([#21](https://github.com/papierleicht/papierleicht-app/issues/21)) ([440a796](https://github.com/papierleicht/papierleicht-app/commit/440a796d8f15724671d3edd6ef2c9e9077a4f3a5))
* **updates:** show what is new in German before and after an update ([#22](https://github.com/papierleicht/papierleicht-app/issues/22)) ([c2bc26f](https://github.com/papierleicht/papierleicht-app/commit/c2bc26ffda641285f281f93fc3c9e6d928558a84))


### Bug Fixes

* no busy box flashing in the corner when the app starts ([#18](https://github.com/papierleicht/papierleicht-app/issues/18)) ([184f55b](https://github.com/papierleicht/papierleicht-app/commit/184f55b8279e8a950f33b5fb1bd81cf400a984d5))

## [1.2.0](https://github.com/papierleicht/E-Rechnung-Studio/compare/v1.1.1...v1.2.0) (2026-11-15)


### Features

* **tax:** compute the tax on the margin from purchase prices ([#13](https://github.com/papierleicht/E-Rechnung-Studio/issues/13)) ([c38a5f4](https://github.com/papierleicht/E-Rechnung-Studio/commit/c38a5f453b5ad2166041cb507f8b3f2ee9740ecf))
* **updates:** offer to move the app where updates can install ([#12](https://github.com/papierleicht/E-Rechnung-Studio/issues/12)) ([669425c](https://github.com/papierleicht/E-Rechnung-Studio/commit/669425c2cf865bc383dc89badf243933a39031d9))

## [1.1.1](https://github.com/papierleicht/E-Rechnung-Studio/compare/v1.1.0...v1.1.1) (2026-11-15)


### Bug Fixes

* **updates:** check at every start and on request ([#9](https://github.com/papierleicht/E-Rechnung-Studio/issues/9)) ([fa2b249](https://github.com/papierleicht/E-Rechnung-Studio/commit/fa2b249f1f6a0e1449a5c6a9f2bb549ccdb75888))

## [1.1.0](https://github.com/papierleicht/E-Rechnung-Studio/compare/v1.0.0...v1.1.0) (2026-11-15)


### Features

* reset the app from the settings, optionally keeping the setup ([#7](https://github.com/papierleicht/E-Rechnung-Studio/issues/7)) ([b7182b1](https://github.com/papierleicht/E-Rechnung-Studio/commit/b7182b1360a5bf09e9c087cf70705ab409cca7ca))

## 1.0.0 (2026-11-07)

Erste öffentliche Version von E-Rechnung-Studio. Das Repository beginnt mit
diesem Stand; die Entwicklungsgeschichte davor ist nicht enthalten.

- Unternehmen, Kunden und Artikel verwalten; Rechnungen, Gutschriften,
  Anzahlungsrechnungen und Angebote mit eigenen Nummernkreisen erstellen;
  wiederkehrende Rechnungen als Entwürfe zur Prüfung.
- ZUGFeRD/Factur-X (BASIC, EN 16931, EXTENDED) und XRechnung 3.0 in CII und
  UBL erzeugen, mit eingebundenen XSD- und Geschäftsregeln prüfen und als
  PDF/A-3b mit XML-Anhang ausgeben.
- Ausgaben und Belege: Eingangsrechnungen als PDF oder XML prüfen, verwalten
  und mit Vorsteuer erfassen; Kassenbons und Fotos erfassen, Anschaffungen
  abschreiben.
- Zahlungen: Zahlungshinweise und SEPA-QR-Codes, Teilzahlungen und
  Ratenpläne, CSV-Import von Kontoumsätzen, Bankabruf über FinTS mit eigener
  Produktkennung, Rechnungsabgleich, Zahlungserinnerungen und Mahnungen.
- Konto & Finanzen: Einnahmen, Ausgaben und Ergebnis je Monat und Jahr,
  „Reicht das Geld?“ mit offenen Posten und anstehenden Steuern, Konten aus
  CSV-Importen benennen und entfernen.
- Steuern: Steuertermine und Werte für Mein ELSTER (Voranmeldung,
  Zusammenfassende Meldung, EÜR), Jahresübersicht nach Steuerart mit Umsatz-,
  Einkommen- und Gewerbesteuer, Steuerprofil für Gewerbe oder freiberufliche
  Tätigkeit, DATEV-Export, Hinweise zu Steuerfällen als Vorschlag ohne
  Beratung.
- GoBD: fortlaufendes Änderungsprotokoll, Prüfer-Export und
  Verfahrensdokumentation.
- Daten sichern und wiederherstellen; Rechnungen, Angebote und Erinnerungen
  per E-Mail über das eigene SMTP-Konto versenden.
- Shop-Bestellungen aus Shopify, WooCommerce, Shopware 6, Gambio, Wix und
  PrestaShop als Rechnungsentwürfe übernehmen.
- Chat & Markt: Community-Chat sowie Angebote und Gesuche unter Unternehmern.
- Desktop-Pakete für macOS, Windows und Linux (AppImage), jeweils für `amd64`
  und `arm64`, mit Update-Prüfung über GitHub Releases; Updates installiert die
  App nur mit gültiger Ed25519-Signatur.
- Kommandozeile `e-rechnung-studio-cli` zum Prüfen und Erzeugen von
  Rechnungen.
