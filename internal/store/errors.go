// SPDX-License-Identifier: MIT

package store

// Catalogue keys for validation failures. The store stays language-neutral:
// the interface renders Key with the selected i18n catalogue.
const (
	KeyLoftNameRequired     = "store.loft.name.required"
	KeyLoftNotEmpty         = "store.loft.not.empty"
	KeyLoftMissing          = "store.loft.missing"
	KeyContactNameRequired  = "store.contact.name.required"
	KeyContactEntityMissing = "store.contact.entity.missing"
	KeyContactMissing       = "store.contact.missing"
	KeyContactInUse         = "store.contact.in.use"
	KeyRingRequired         = "store.ring.required"
	KeyRingInvalid          = "store.ring.invalid"
	KeyRingDuplicate        = "store.ring.duplicate"
	KeySexInvalid           = "store.sex.invalid"
	KeyPrecisionInvalid     = "store.precision.invalid"
	KeyPigeonMissing        = "store.pigeon.missing"
	KeyPigeonHasOffspring   = "store.pigeon.has.offspring"
	KeyPigeonInUse          = "store.pigeon.in.use"
	KeyPigeonsInUse         = "store.pigeons.in.use"
	KeyPigeonParentSelf     = "store.pigeon.parent.self"
	KeyPigeonParentCycle    = "store.pigeon.parent.cycle"
	KeyPigeonSireFemale     = "store.pigeon.sire.female"
	KeyPigeonDamMale        = "store.pigeon.dam.male"
	KeyGenerationsInvalid   = "store.generations.invalid"
	KeyTreeDirectionInvalid = "store.tree.direction.invalid"
	KeyStatusInvalid        = "store.status.invalid"
	KeyPhenotypeInvalid     = "store.phenotype.invalid"
	KeySireOriginLinked     = "store.origin.sire.linked"
	KeyDamOriginLinked      = "store.origin.dam.linked"

	KeySeasonNameRequired = "store.season.name.required"
	KeySeasonMissing      = "store.season.missing"
	KeyPairSamePigeon     = "store.pair.same.pigeon"
	KeyPairCockFemale     = "store.pair.cock.female"
	KeyPairHenMale        = "store.pair.hen.male"
	KeyPairCycle          = "store.pair.cycle"

	KeyPairMissing          = "store.pair.missing"
	KeyPairNotPlanned       = "store.pair.not.planned"
	KeyPairNotActive        = "store.pair.not.active"
	KeyPairNestRequired     = "store.pair.nest.required"
	KeyPairDateInvalid      = "store.pair.date.invalid"
	KeyClutchMissing        = "store.clutch.missing"
	KeyClutchAlreadyHatched = "store.clutch.already.hatched"
	KeyClutchEggsInvalid    = "store.clutch.eggs.invalid"
	KeyClutchDateInvalid    = "store.clutch.date.invalid"
	KeyOffspringTooMany     = "store.offspring.too.many"

	KeyRaceNameRequired       = "store.race.name.required"
	KeyRaceMissing            = "store.race.missing"
	KeyRaceKindInvalid        = "store.race.kind.invalid"
	KeyRaceDistanceInvalid    = "store.race.distance.invalid"
	KeyRaceTimeInvalid        = "store.race.time.invalid"
	KeyRaceEntryMissing       = "store.race.entry.missing"
	KeyRaceEntryDuplicate     = "store.race.entry.duplicate"
	KeyRaceEntryStatusInvalid = "store.race.entry.status.invalid"
	KeyRaceReleaseMissing     = "store.race.release.missing"
	KeyRaceArrivalInvalid     = "store.race.arrival.invalid"

	KeyRaceImportEntryMissing   = "store.race.import.entry.missing"
	KeyRaceImportArrivalMissing = "store.race.import.arrival.missing"
	KeyRaceImportPlacingInvalid = "store.race.import.placing.invalid"
	KeyRaceImportPointsInvalid  = "store.race.import.points.invalid"
	KeyRaceImportMappingInvalid = "store.race.import.mapping.invalid"
	KeyRaceReportQualifyInvalid = "store.race.report.qualify.invalid"

	KeyRaceProfileUnitInvalid     = "store.race.profile.unit.invalid"
	KeyRaceProfileRoundingInvalid = "store.race.profile.rounding.invalid"
	KeyRaceProfileTieInvalid      = "store.race.profile.tie.invalid"
	KeyRaceProfileMinimumInvalid  = "store.race.profile.minimum.invalid"

	KeyAttachmentTypeInvalid = "store.attachment.type.invalid"
	KeyAttachmentEntity      = "store.attachment.entity.missing"
	KeyAttachmentName        = "store.attachment.name.required"
	KeyAttachmentMIME        = "store.attachment.mime.invalid"
	KeyAttachmentEmpty       = "store.attachment.empty"

	KeyErrorUnexpected   = "store.error.unexpected"
	KeyAttachmentLarge   = "store.attachment.too.large"
	KeyAttachmentMissing = "store.attachment.missing"
	KeyAttachmentInUse   = "store.attachment.in.use"
	KeyPhotoNotImage     = "store.photo.not.image"
	KeyPhotoTooLarge     = "store.photo.too.large"
	KeyPhotoWrongBird    = "store.photo.wrong.bird"
	KeyPhotoWrongContact = "store.photo.wrong.contact"

	KeyImportEmpty           = "store.import.empty"
	KeyImportMappingMissing  = "store.import.mapping.missing"
	KeyImportLoftMissing     = "store.import.loft.missing"
	KeyImportRowLength       = "store.import.row.length"
	KeyImportDuplicateInFile = "store.import.duplicate.in.file"

	KeyImportFileUnreadable = "store.import.file.unreadable"
	KeyImportFileLarge      = "store.import.file.large"
	KeyImportFileInvalid    = "store.import.file.invalid"
	KeyImportParseFailed    = "store.import.parse.failed"

	KeyDocumentKindInvalid      = "store.document.kind.invalid"
	KeyDocumentTemplateRequired = "store.document.template.required"
	KeyDocumentEntityMissing    = "store.document.entity.missing"
	KeyDocumentEmpty            = "store.document.empty"
	KeyDocumentTooLarge         = "store.document.too.large"
	KeyDocumentParamsInvalid    = "store.document.params.invalid"
	KeyCalculatorParents        = "store.calculator.parents"
	KeyCalculatorSame           = "store.calculator.same"
	KeyCalculatorConflict       = "store.calculator.conflict"
	KeyCalculatorColour         = "store.calculator.colour"
	KeyCalculatorBase           = "store.calculator.base"
	KeyCalculatorPattern        = "store.calculator.pattern"
	KeyCalculatorHidden         = "store.calculator.hidden"
	KeyCalculatorFemaleBase     = "store.calculator.female.base"
	KeyHealthPigeonRequired     = "store.health.pigeon.required"
	KeyHealthKindRequired       = "store.health.kind.required"
	KeyHealthDateInvalid        = "store.health.date.invalid"
	KeyHealthMissing            = "store.health.missing"
	KeyProfileLogoInvalid       = "store.profile.logo.invalid"
	KeyProfileLogoTooLarge      = "store.profile.logo.too.large"
)

// Error is a rejected write. Callers use errors.As to read the key and show a
// translated message; Value carries the rejected input when there is one.
type Error struct {
	Key   string
	Value string
	Cause error
}

func (e *Error) Error() string {
	msg := "store: " + e.Key
	if e.Value != "" {
		msg += ": " + e.Value
	}
	if e.Cause != nil {
		msg += ": " + e.Cause.Error()
	}
	return msg
}

// Unwrap keeps the original error available to errors.Is and errors.As.
func (e *Error) Unwrap() error { return e.Cause }

func invalid(key, value string) error {
	return &Error{Key: key, Value: value}
}
