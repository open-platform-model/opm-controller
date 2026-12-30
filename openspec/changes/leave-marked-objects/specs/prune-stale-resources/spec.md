## ADDED Requirements

### Requirement: A marked object is left in place by a prune and a delete
The controller MUST NOT delete an object of an instance that the library's delete verdict calls marked to stay: its annotation `opmodel.dev/keep` is there and is not `false`. This holds for a ModuleInstance and a ModulePackage, for the prune of stale resources and for the deletion cleanup, for every kind, and whatever `spec.prune` and `spec.dataPolicy` say. It MUST make no difference who set the annotation. A marked object MUST NOT hold the cleanup finalizer and MUST NOT make the reconcile fail.

#### Scenario: A marked object stays when the app is deleted
- **GIVEN** an instance with `spec.prune: true` that applied two ConfigMaps, one of them marked `true`
- **WHEN** the instance is deleted
- **THEN** the marked ConfigMap is there with the same UID, the other one is gone, and the instance is gone

#### Scenario: A marked object stays when a new version drops it
- **GIVEN** an instance with `spec.prune: true` whose new render holds neither of its two earlier ConfigMaps, one of them marked `true`
- **WHEN** the controller reconciles
- **THEN** the marked ConfigMap is there with the same UID, the other one is gone, and `Ready` is `True`

#### Scenario: A marked claim stays although data may be deleted
- **GIVEN** an instance with `spec.prune: true` and `spec.dataPolicy: Delete` that applied two PersistentVolumeClaims, one of them marked `true`
- **WHEN** the instance is deleted
- **THEN** the marked claim is there with the same UID, and the other one is deleted

#### Scenario: The value false is no mark
- **GIVEN** an instance with `spec.prune: true` and an own ConfigMap whose annotation `opmodel.dev/keep` is `false`
- **WHEN** the instance is deleted
- **THEN** the ConfigMap is gone

#### Scenario: The account may delete only some objects
- **GIVEN** an instance with `spec.prune: true` whose ServiceAccount may read but not delete a marked Secret, and may delete the rest
- **WHEN** the instance is deleted
- **THEN** no delete is sent for the Secret, and the instance is gone

### Requirement: A marked object that left the render is no longer tracked
A marked object that a prune left in place MUST leave `status.inventory` as every object left in place does. The controller MUST NOT delete it later, also not after the mark is taken off. When a later render of the same instance holds the object again, the controller MUST take it back without a further step, and the object MUST keep its UID.

#### Scenario: The mark is taken off afterwards
- **GIVEN** a marked ConfigMap that a prune left in place
- **WHEN** the annotation is removed and the instance is changed and reconciled again
- **THEN** the ConfigMap is still there

#### Scenario: A new install takes the object back
- **GIVEN** a marked ConfigMap that stayed when its instance was deleted
- **WHEN** the same instance is created again under the same name in the same namespace
- **THEN** the ConfigMap has the same UID, is listed in `status.inventory`, and `Ready` is `True`

### Requirement: A marked claim is named as left behind and not as kept
The prune result MUST name a marked PersistentVolumeClaim among the objects left behind, with the library's reason and message for the mark, and MUST NOT name it as a kept claim, whatever `spec.dataPolicy` says. It MUST do so also when the claim carries an earlier identity of the instance or lost its instance name label.

#### Scenario: A marked and an unmarked claim under Keep
- **GIVEN** a stale set of two own claims, one of them marked `true`, and no `spec.dataPolicy`
- **WHEN** the controller prunes the stale set
- **THEN** the result names the marked claim as left behind with the reason `marked-keep` and only the other one as kept

#### Scenario: A marked claim with an earlier identity
- **GIVEN** a marked claim that carries the previous identity of the instance, and no `spec.dataPolicy`
- **WHEN** the controller prunes it with the current and the previous identity
- **THEN** the result names it as left behind with the reason `marked-keep`, and not as another instance's

### Requirement: The description of spec.prune names the mark
The description of `spec.prune`, which `kubectl explain` and the resource reference show, MUST say for ModuleInstance and ModulePackage that an object marked with `opmodel.dev/keep` is left in place.

#### Scenario: The description of spec.prune is read
- **WHEN** the description of `spec.prune` is read in `kubectl explain` or the resource reference
- **THEN** it names the annotation `opmodel.dev/keep` and says that such an object is not deleted

### Requirement: The description of spec.dataPolicy names the mark
The description of `spec.dataPolicy` MUST say for ModuleInstance and ModulePackage that a claim marked with `opmodel.dev/keep` stays also with `Delete`.

#### Scenario: The description of spec.dataPolicy is read
- **WHEN** the description of `spec.dataPolicy` is read in `kubectl explain` or the resource reference
- **THEN** it names the annotation `opmodel.dev/keep` and says that such a claim stays also with `Delete`
