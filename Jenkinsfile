// Pipeline de zoltar, exécuté par le Jenkins de zoltar-infra (ADR-0002 ; ADR-0007 de zoltar-infra).
// Git flow et promotion par hash d'arbre (ADR-0004 de zoltar-infra) :
//   - PR vers develop ou main : gofmt, vet, tests, golangci-lint, tests d'intégration
//     contre Postgres, smoke test, compatibilité N-1 avec l'image de main (aucun push)
//   - PR vers main : seules develop et hotfix/* sont admises, main doit être ancêtre
//     de la branche ; develop -> l'image doit exister, hotfix/* -> elle est construite
//   - develop (staging) : construit et pousse ghcr.io/lordkode/zoltar:tree-<hash> si absente
//   - main (prod) : retrouve l'image, sinon ÉCHEC (jamais de rebuild)
//   - tag vX.Y.Z (posé à la main sur main) : tag de version sur le même digest
// Jenkins ne construit que develop, main, les PR du repo (jamais des forks) et les tags v*.
// La logique est dans scripts/ci.sh, reproductible en local.

pipeline {
  agent any

  options {
    buildDiscarder(logRotator(numToKeepStr: '30'))
    disableConcurrentBuilds()
    timeout(time: 30, unit: 'MINUTES')
    timestamps()
  }

  environment {
    // Dans jenkins_home : visibles au même chemin par le démon de build
    CI_CACHE = "${env.JENKINS_HOME}/caches"
    // Identifiants GHCR propres au build, supprimés à la fin
    DOCKER_CONFIG = "${env.WORKSPACE_TMP}/docker"
  }

  stages {
    stage('Go : fmt, vet, tests') {
      when { changeRequest() }
      steps { sh 'scripts/ci.sh go' }
    }

    stage('golangci-lint') {
      when { changeRequest() }
      steps { sh 'scripts/ci.sh lint' }
    }

    stage("Tests d'intégration (Postgres)") {
      when { changeRequest() }
      steps { sh 'scripts/ci.sh db-tests' }
    }

    stage('Smoke test') {
      when { changeRequest() }
      steps { sh 'scripts/smoke.sh' }
    }

    stage('Compatibilité N-1') {
      when { changeRequest() }
      steps { sh 'scripts/ci.sh compat' }
    }

    stage('Connexion à GHCR') {
      when {
        anyOf {
          branch 'develop'
          branch 'main'
          buildingTag()
          changeRequest target: 'main'
        }
      }
      steps {
        withCredentials([usernamePassword(credentialsId: 'github',
                                          usernameVariable: 'GHCR_USER',
                                          passwordVariable: 'GHCR_TOKEN')]) {
          sh 'scripts/ci.sh login'
        }
      }
    }

    stage('Promotion vers main') {
      when { changeRequest target: 'main' }
      steps {
        sh 'scripts/ci.sh promotion'
        script { publishDigest(env.CHANGE_BRANCH.startsWith('hotfix/') ? 'staging (hotfix à valider)' : 'prod (après merge et tag)') }
      }
    }

    stage('Image de staging') {
      when { branch 'develop' }
      steps {
        sh 'scripts/ci.sh image'
        script { publishDigest('staging') }
      }
    }

    stage('Image de prod (sans rebuild)') {
      when { branch 'main' }
      steps {
        sh 'scripts/ci.sh require'
        script { publishDigest('prod') }
      }
    }

    stage('Release') {
      when { buildingTag() }
      steps {
        sh 'scripts/ci.sh release'
        script { publishDigest('prod') }
      }
    }
  }

  post {
    always {
      sh 'rm -rf "$DOCKER_CONFIG"'
      // Le démon de build garde images et cache : on purge ce qui n'a pas servi depuis une semaine.
      sh 'docker image prune -f --filter until=168h >/dev/null; docker builder prune -f --filter until=168h >/dev/null'
    }
  }
}

// Le digest à reporter dans zoltar-infra : dans le journal et en description du build.
def publishDigest(String target) {
  def digest = sh(script: 'scripts/ci.sh digest', returnStdout: true).trim()
  currentBuild.description = "ZOLTAR_DIGEST=${digest} (${target})"
  echo """Image ghcr.io/lordkode/zoltar@${digest}
Dans zoltar-infra/stacks/zoltar/envs/<env>/config.env, pour ${target} :
ZOLTAR_DIGEST=${digest}"""
}
