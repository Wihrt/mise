# 9. Ansible entre au catalogue, testé par Molecule et ansible-lint

Date : 2026-12-04

## Statut

Proposé

## Contexte

Le catalogue (ADR 8) décrit go, python, docker et helm. Un dépôt qui contient des rôles Ansible n'est ni détecté ni outillé : rien n'exige qu'un rôle soit converge, idempotent et vérifié, ni qu'il passe un lint.

Spec : `docs/superpowers/specs/2026-12-04-ansible-au-catalogue-design.md`.

Options considérées :

- Molecule (pilote Docker, images geerlingguy) pour l'acceptation, ansible-lint en profil `production` pour l'analyse statique (il lance `ansible-playbook --syntax-check` et yamllint).
- ansible-test : conçu pour les collections, que l'utilisateur ne publie pas.
- Testinfra pour la vérification : une seconde langue de test, alors que `verify.yml` en Ansible suffit.
- KICS : chevauche ansible-lint ; le provisionnement passe par Terraform.

## Décision

Une entrée `ansible` (transverse) du catalogue, détectée par `ansible.cfg` à la racine ou `roles/<rôle>/tasks/main.yml` à toute profondeur. Elle exige les besoins `acceptance` (Molecule) et `sast` (ansible-lint), les outils mise `ansible-core`, `ansible-lint`, `yamllint`, `molecule`, et une tâche `setup` qui lance `ansible-galaxy`. Le skill `ansible-role` dit comment les brancher.

## Conséquences

- Pas de `unit` ni de `mutation` pour Ansible : Molecule est le test de frontière, et aucun outil de mutation n'existe.
- La CI d'un dépôt Ansible a besoin d'un démon Docker (docker-in-docker sur GitLab) et de conteneurs `privileged` pour systemd.
- Le pilote Docker de Molecule (`molecule-plugins[docker]`) n'est pas vérifié par l'audit : son absence se voit au premier `molecule test`.
