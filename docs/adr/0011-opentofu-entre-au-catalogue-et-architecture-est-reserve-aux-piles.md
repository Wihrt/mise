# 11. OpenTofu entre au catalogue, et `architecture` est réservé aux piles de code

Date : 2026-12-10

## Statut

Accepté

## Contexte

Le catalogue (`harness/internal/domain/catalog/catalog.go`, ADR 0008) connaît `go`, `python`, `docker` et `helm`. Un dépôt OpenTofu ou Terraform n'en déclenche aucun : `repo-stack` le classe `stack=none`, et les règles de `repo-tooling` et `opentofu-local` (fmt, validate, tflint, `trivy config`, `tofu test`) ne sont tenues que par le texte, ce que `2026-12-01-outillage-impose-design.md` a écarté.

L'entrée `helm` exige `architecture` (`catalog.go:117`), rempli par `lint:k8s` : `helm lint`, kubeconform (du lint) et PSS restricted (une politique de sécurité). Ce besoin n'y nomme pas une règle de structure, comme il le fait pour Go et Python (couches hexagonales). Une entrée OpenTofu écrite sur ce modèle reproduirait la confusion.

La détection sait dire « ce chemin existe » (`Has`) et « un fichier de ce nom existe » (`Named`), pas « un fichier de cette extension existe ».

Options considérées :

- Détecter OpenTofu par `.terraform.lock.hcl` : aucun code nouveau, mais manque le dépôt ancien sans verrou commité et le module réutilisable.
- Détecter par `*.tf` hors `.git/`, `.terraform/`, `testdata/`, `examples/` : une fonction de détection de plus, attrape tout dépôt qui porte de l'infrastructure.
- Exclusions configurables dans `stack.toml` : souple, mais une déclaration de plus à auditer, sans faux positif réel qui la demande.
- Garder `architecture` sur Helm et l'exiger d'OpenTofu : uniforme, mais le besoin y nomme du lint et de la sécurité.

## Décision

Nous ajoutons au catalogue une entrée `opentofu`, `Transverse`, détectée par un fichier `*.tf` hors `.git/`, `.terraform/`, `testdata/` et `examples/` (liste fixe), qui exige `unit` (`tofu test`) et `sast` (`trivy config`), et requiert `opentofu`, `tflint` et `trivy` épinglés et `tflint --init` dans `setup`. Le lint (fmt, validate, tflint) est du socle, pas un besoin. Dans la même merge request, `helm` cesse d'exiger `architecture` (besoins `unit`, `mutation`, `sast`, PSS sous `sast`), et le catalogue tient un invariant vérifié par un test unitaire du paquet `catalog` : une entrée `Transverse` n'a jamais `architecture` dans ses besoins.

Spec : `claude/docs/specs/2026-12-10-outil-opentofu-design.md`.

## Conséquences

- Un dépôt d'infrastructure est audité comme un chart : outil détecté, besoins exigés, dépendances vérifiées, commits de fonctionnalité bloqués par `tooling-guard` jusqu'à son `chore(tooling)`.
- La prochaine entrée transverse (Ansible, Kustomize) ne peut pas exiger `architecture` sans rediscuter l'invariant.
- Les dépôts Helm déjà migrés gardent une entrée `[tests.helm.architecture]` devenue facultative ; leur `chore(tooling)` la retire et branche PSS sous `sast`.
- Plus difficile : un dépôt applicatif avec un `deploy/` OpenTofu reçoit les exigences OpenTofu, y compris au moins un `*.tftest.hcl`.
- À revoir si un faux positif réel de détection apparaît (exclusions configurables), ou si un dépôt OpenTofu demande une vraie règle de structure des modules (l'invariant se rediscute alors).
