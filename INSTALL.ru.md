# Установка Misogynetes

Misogynetes — сатира на мизогинистов в мире Kubernetes: `kubectl`, который ведёт себя так, как, по их мнению, ведут себя женщины. Он существует в двух видах. `misogynectl` — обёртка над `kubectl` для вашего компьютера. Admission webhook рассказывает всем, кто меняет что-нибудь в пространстве имён, где его включили, что там сломано, а в строгом режиме отклоняет изменения, пока его не выслушают. На этой странице описана установка обоих, а также документации и упражнений к ним.

## Что можно установить

| Приложение | Что оно делает | Cozystack | Любой Kubernetes | Свой компьютер |
| --- | --- | --- | --- | --- |
| Misogynetes | Вебхук в одном кластере | да | да, с помощью Helm | нет: он отвечает API-серверу |
| Misogynetes Handbook | Эта документация в виде сайта | да | да, с помощью Helm | [на сайте](https://tym83.github.io/misogynetes/) |
| Misogynetes Lab | Шесть упражнений с `misogynectl` в браузере | да | да, с помощью Helm | [на сайте](https://tym83.github.io/misogynetes/lab/) |
| Misogynetes Workbench | Всё перечисленное выше одним заказом | да | нет: ему нужны Flux и каталог Cozystack; установите три чарта | нет |
| `misogynectl` | Обёртка над `kubectl` | нет, это программа | нет, это программа | да, в Linux и macOS |

Чтобы понять, о чём речь, ничего не устанавливая, откройте [упражнения](https://tym83.github.io/misogynetes/lab/).

## В Cozystack

[Cozystack](https://cozystack.io) — платформа для построения облаков. Её администратор подключает каталоги приложений, а тенанты заказывают из них.

### Что понадобится

- Cozystack 1.7.1 или новее: более ранние версии не умеют подключать каталог таким способом. Команды на этой странице выполнены на версии 1.8.1.
- Для подключения каталога — kubeconfig администратора платформы. Для заказа — kubeconfig тенанта или роль `super-admin` в нём. Роли `admin` доступны только приложения из состава Cozystack.
- Для вебхука — кластер Kubernetes, который тенант заказал в Cozystack (приложение `Kubernetes`). Документации и упражнениям кластер не нужен.
- Немного ресурсов: вебхук запрашивает 10m процессора и 32 МиБ памяти в кластере тенанта, документация и упражнения — по 10m и 16 МиБ в самом тенанте. Тома не нужны.

### Как получить cozypkg и flux

Понадобятся `cozypkg`, менеджер пакетов Cozystack, и программа `flux`, с помощью которой `cozypkg` скачивает каталог. Берите `cozypkg` из последнего релиза Cozystack, даже если сама платформа старше. Команды ниже кладут обе программы в `~/.local/bin`.

Linux (для процессора ARM укажите `ARCH=arm64`):

```bash
ARCH=amd64
mkdir -p ~/.local/bin && cd "$(mktemp -d)"
curl -fsSLO https://github.com/cozystack/cozystack/releases/download/v1.8.1/cozypkg-linux-$ARCH.tar.gz
curl -fsSLO https://github.com/cozystack/cozystack/releases/download/v1.8.1/cozypkg-checksums.txt
sha256sum --check --ignore-missing cozypkg-checksums.txt
tar -xzf cozypkg-linux-$ARCH.tar.gz -C ~/.local/bin cozypkg
curl -fsSLO https://github.com/fluxcd/flux2/releases/download/v2.10.2/flux_2.10.2_linux_$ARCH.tar.gz
curl -fsSLO https://github.com/fluxcd/flux2/releases/download/v2.10.2/flux_2.10.2_checksums.txt
sha256sum --check --ignore-missing flux_2.10.2_checksums.txt
tar -xzf flux_2.10.2_linux_$ARCH.tar.gz -C ~/.local/bin flux
cd - && export PATH="$HOME/.local/bin:$PATH"
```

macOS (для компьютера Mac с процессором Intel укажите `ARCH=amd64`):

```bash
ARCH=arm64
mkdir -p ~/.local/bin && cd "$(mktemp -d)"
curl -fsSLO https://github.com/cozystack/cozystack/releases/download/v1.8.1/cozypkg-darwin-$ARCH.tar.gz
curl -fsSLO https://github.com/cozystack/cozystack/releases/download/v1.8.1/cozypkg-checksums.txt
shasum -a 256 --check --ignore-missing cozypkg-checksums.txt
tar -xzf cozypkg-darwin-$ARCH.tar.gz -C ~/.local/bin cozypkg
curl -fsSLO https://github.com/fluxcd/flux2/releases/download/v2.10.2/flux_2.10.2_darwin_$ARCH.tar.gz
curl -fsSLO https://github.com/fluxcd/flux2/releases/download/v2.10.2/flux_2.10.2_checksums.txt
shasum -a 256 --check --ignore-missing flux_2.10.2_checksums.txt
tar -xzf flux_2.10.2_darwin_$ARCH.tar.gz -C ~/.local/bin flux
cd - && export PATH="$HOME/.local/bin:$PATH"
```

Каждая проверка должна вывести `OK`. После этого `cozypkg --version` выводит `cozypkg version v1.8.1`, а `flux --version` — `flux version 2.10.2`.

### Администратору: подключить каталог

Это делают один раз для всей платформы, с kubeconfig её администратора:

```bash
cozypkg tap oci://ghcr.io/tym83/misogynetes/catalog:v0.4.1
```

```text
Tapped oci://ghcr.io/tym83/misogynetes/catalog:v0.4.1
  OCIRepository/tap-misogynetes-catalog
  PackageSource/misogynetes.apps
Tapping installs nothing. Install an app with:
  cozypkg add misogynetes.apps
A privileged install component is not installed until you confirm it with 'cozypkg add --allow-privileged'.
```

Теперь платформа знает о каталоге, но тенанты его ещё не видят. Приложения становятся доступны им, когда создан объект `Package`:

```bash
kubectl apply -f - <<EOF
apiVersion: cozystack.io/v1alpha1
kind: Package
metadata:
  name: misogynetes.apps
spec:
  variant: default
EOF
kubectl wait package/misogynetes.apps --for=condition=Ready --timeout=5m
```

После этого API-сервер Cozystack перезапускается, чтобы узнать о новых видах объектов. Это занимает до трёх минут. Дождитесь, пока новые виды появятся в списке и перезапуск закончится:

```bash
until kubectl api-resources --api-group=apps.cozystack.io 2>/dev/null | grep misogynetes; do sleep 5; done
kubectl -n cozy-system rollout status deployment/cozystack-api
```

```text
misogynetes                 apps.cozystack.io/v1alpha1   true   Misogynetes
misogynetes-handbooks       apps.cozystack.io/v1alpha1   true   MisogynetesHandbook
misogynetes-labs            apps.cozystack.io/v1alpha1   true   MisogynetesLab
misogynetes-workbenches     apps.cozystack.io/v1alpha1   true   MisogynetesWorkbench
```

**Не нажимайте Enter в ответ на все вопросы `cozypkg add`.** В выводе команды `tap` предлагается выполнить `cozypkg add misogynetes.apps`: эта команда создаёт такой же `Package`. Но в версии 1.8.1 она сначала спрашивает, какой вариант выбрать для каждого пакета платформы, который упомянут где-либо в зависимостях и не установлен, даже если каталогу он не нужен:

```text
PackageSource: cozystack.keycloak
Available variants:
  1. default
Select variant [1]:
```

Enter здесь означает согласие. На платформе без OIDC так установятся Keycloak, его оператор и пакет `cozystack.cozyplane-cilium-crds`, который относится к другому сетевому плагину. Если вы увидели такой вопрос, нажмите Ctrl-C: пока вы не ответили на последний вопрос, ничего не создаётся. Затем воспользуйтесь манифестом.

Команда `tap` не проверяет подписи. Каталог подписан тем процессом GitHub Actions, который его собрал, и до подключения подпись можно проверить программой [cosign](https://docs.sigstore.dev/cosign/system_config/installation/):

```bash
cosign verify ghcr.io/tym83/misogynetes/catalog:v0.4.1 \
  --certificate-identity https://github.com/tym83/misogynetes/.github/workflows/publish.yml@refs/heads/main \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com
```

### Тенанту: заказать приложения

Откройте в панели управления маркетплейс своего тенанта, выберите Misogynetes и укажите в поле `cluster` имя одного из своих кластеров Kubernetes. Для документации и упражнений настройки не нужны.

То же самое манифестами, для тенанта `example`, кластер которого называется `apps`:

```bash
kubectl apply -f - <<EOF
apiVersion: apps.cozystack.io/v1alpha1
kind: Misogynetes
metadata:
  name: demo
  namespace: tenant-example
spec:
  cluster: apps
---
apiVersion: apps.cozystack.io/v1alpha1
kind: MisogynetesHandbook
metadata:
  name: demo
  namespace: tenant-example
spec: {}
---
apiVersion: apps.cozystack.io/v1alpha1
kind: MisogynetesLab
metadata:
  name: demo
  namespace: tenant-example
spec: {}
EOF
```

Заказ готов, когда в столбце `READY` стоит `True`; обычно это занимает не больше минуты:

```bash
kubectl -n tenant-example get misogynetes.apps.cozystack.io,misogynetes-handbooks,misogynetes-labs
```

### Пользоваться вебхуком

Теперь вебхук работает в кластере `apps`, в пространстве имён `misogynetes-demo`. Получите kubeconfig этого кластера:

```bash
kubectl -n tenant-example get tenantsecret kubernetes-apps-admin-kubeconfig \
  -o go-template='{{index .data "admin.conf" | base64decode}}' > apps.kubeconfig
```

Затем перейдите к разделу [«Проверить вебхук»](#проверить-вебхук) и выполните его команды, предварительно задав `export KUBECONFIG=$PWD/apps.kubeconfig`.

### Открыть документацию и упражнения

Дайте сайту собственное имя, которое указывает на ingress вашего тенанта. Какие имена подходят, знает администратор:

```bash
kubectl -n tenant-example patch misogynetes-lab demo --type merge -p '{"spec":{"host":"lab.example.org"}}'
```

Сертификат для сайта выпускает cert-manager, после чего сайт открывается по адресу <https://lab.example.org>. Для документации `host` задают так же.

Без имени сайт может открыть только администратор платформы, потому что ролям тенанта не разрешено перенаправлять порты:

```bash
kubectl -n tenant-example port-forward service/misogynetes-lab-demo 8080:80
```

Тогда страница доступна по адресу <http://localhost:8080>. Service документации называется `misogynetes-handbook-demo`.

### Обновить

Возьмите актуальную версию `cozypkg`, выполните `tap` с новым тегом и посмотрите, какую ревизию скачала платформа:

```bash
kubectl -n cozy-system get ocirepository tap-misogynetes-catalog \
  -o jsonpath='{.spec.ref.tag}{"\n"}{.status.artifact.revision}{"\n"}'
```

```text
v0.4.1
sha256:b634afbf7c010f17556c22ed30e9fb237cda75de69367a7a3fa703b2eba035bb
```

Сразу после `tap` во второй строке может оставаться прежний digest. Повторяйте команду, пока он не изменится; в нашей проверке на это ушло несколько секунд. Заказы тенантов после этого обновляются сами, добавлять каталог заново не нужно.

### Удалить

Сначала тенанты удаляют свои заказы:

```bash
kubectl -n tenant-example delete misogynetes.apps.cozystack.io demo
kubectl -n tenant-example delete misogynetes-handbook demo
kubectl -n tenant-example delete misogynetes-lab demo
```

Затем администратор удаляет пакет и отключает каталог. Команда `cozypkg del` попросит подтверждения:

```bash
cozypkg del misogynetes.apps
cozypkg untap misogynetes.apps
```

В кластере тенанта остаётся пустое пространство имён `misogynetes-demo`; удалите его командой `kubectl delete namespace misogynetes-demo`. Если удалить пакет, пока заказы существуют, они продолжат работать, но увидеть или удалить их через `apps.cozystack.io` уже никто не сможет.

## В любом Kubernetes

Понадобятся `kubectl`, [Helm](https://helm.sh/docs/intro/install/) 3.8 или новее и права администратора кластера, потому что вебхук регистрируется для всего кластера. Cozystack, Flux и cert-manager не нужны. Команды ниже выполнены на Kubernetes 1.38 в [kind](https://kind.sigs.k8s.io/).

### Установить вебхук

```bash
helm install misogynetes oci://ghcr.io/tym83/charts/misogynetes --version 0.4.1 \
  --namespace misogynetes --create-namespace --wait
```

### Проверить вебхук

Пока у пространства имён нет метки, вебхук ничего не говорит. Он вступает в разговор, когда с каким-нибудь подом в этом пространстве что-то не так, поэтому в примере запускается под с несуществующим образом:

```bash
kubectl create namespace shop
kubectl label namespace shop misogynetes.dev/mode=warn
kubectl -n shop create deployment web --image=registry.example.org/no-such-image:v1
sleep 30
kubectl -n shop scale deployment web --replicas=2
```

```text
Warning: So, pod/web-5b6969b9fb-l22t4… it's ImagePullBackOff. And it's like there's this pressure, right here. 😣
Warning: (she just wants to be heard: kubectl annotate namespace shop misogynetes.dev/heard-at=<now>. Misogynetes, a satire of misogynists.)
deployment.apps/web scaled
```

Слова каждый раз другие, и один и тот же человек слышит их не чаще чем раз в пять минут. В пространстве имён с меткой `enforce` вебхук отклоняет изменения, пока его не выслушают:

```bash
kubectl label namespace shop misogynetes.dev/mode=enforce --overwrite
sleep 10
kubectl -n shop scale deployment web --replicas=3
```

```text
Error from server (Forbidden): admission webhook "enforce.misogynetes.dev" denied the request: … Nothing was changed. Listen first: kubectl annotate namespace shop misogynetes.dev/heard-at=$(date -u +%Y-%m-%dT%H:%M:%SZ) --overwrite (or, in an emergency, annotate the object misogynetes.dev/break-glass=<reason>). …
```

Сделайте то, о чём он просит, и изменение будет принято:

```bash
kubectl annotate namespace shop misogynetes.dev/heard-at=$(date -u +%Y-%m-%dT%H:%M:%SZ) --overwrite
sleep 10
kubectl -n shop scale deployment web --replicas=3
```

Вебхук держит у себя копию списка пространств имён и подов и обновляет её раз в несколько секунд, поэтому в примере есть паузы. Когда закончите, удалите пример командой `kubectl delete namespace shop`.

### Установить документацию и упражнения

```bash
helm install handbook oci://ghcr.io/tym83/charts/misogynetes-handbook --version 0.4.1 \
  --namespace misogynetes-docs --create-namespace --wait
helm install lab oci://ghcr.io/tym83/charts/misogynetes-lab --version 0.4.1 \
  --namespace misogynetes-docs --wait
kubectl -n misogynetes-docs port-forward service/lab 8080:80
```

Откройте <http://localhost:8080>. Документация доступна через `service/handbook`. Чтобы опубликовать сайт, добавьте `--set host=lab.example.org`: чарт создаст Ingress и запросит сертификат у cert-manager. Если cert-manager в кластере нет, добавьте ещё `--set tls=false`, и сайт будет открываться по HTTP.

### Удалить

```bash
helm uninstall misogynetes --namespace misogynetes
helm uninstall handbook lab --namespace misogynetes-docs
kubectl delete namespace misogynetes misogynetes-docs
```

Метки на ваших пространствах имён остаются и без вебхука ни на что не влияют.

## На своём компьютере

`misogynectl` запускает тот `kubectl`, который у вас установлен, поэтому сначала установите [kubectl](https://kubernetes.io/docs/tasks/tools/).

### С помощью krew

Если вы пользуетесь [krew](https://krew.sigs.k8s.io/), менеджером плагинов для kubectl, он сам выберет нужный архив и проверит его контрольную сумму:

```bash
kubectl krew install --manifest-url=https://github.com/tym83/misogynetes/releases/download/v0.4.1/misogyn.yaml
kubectl misogyn version --client
```

Удалить программу можно командой `kubectl krew uninstall misogyn`.

### Без krew

В каждом релизе есть архивы для Linux и macOS. Укажите в `OS` значение `linux` или `darwin`, а в `ARCH` — `amd64` или `arm64`:

```bash
OS=linux ARCH=amd64
cd "$(mktemp -d)"
curl -fsSLO https://github.com/tym83/misogynetes/releases/download/v0.4.1/misogyn-v0.4.1-$OS-$ARCH.tar.gz
curl -fsSLO https://github.com/tym83/misogynetes/releases/download/v0.4.1/misogyn.yaml
grep -A1 "misogyn-v0.4.1-$OS-$ARCH.tar.gz" misogyn.yaml
sha256sum misogyn-v0.4.1-$OS-$ARCH.tar.gz   # on macOS: shasum -a 256
```

Контрольные суммы записаны в манифесте для krew. Сравните два значения, которые вывели последние команды, и, если они совпадают, распакуйте программу:

```bash
mkdir -p ~/.local/bin
tar -xzf misogyn-v0.4.1-$OS-$ARCH.tar.gz
install kubectl-misogyn ~/.local/bin/misogynectl
cd - && export PATH="$HOME/.local/bin:$PATH"
misogynectl version --client
```

Чтобы удалить её, удалите файл `~/.local/bin/misogynectl`.

## Если что-то не работает

**`cozypkg tap` завершается с ошибкой `exec: "flux": executable file not found in $PATH`.** `cozypkg` скачивает каталоги с помощью программы `flux`. Установите её, как описано в разделе [«Как получить cozypkg и flux»](#как-получить-cozypkg-и-flux).

**`cozypkg add` спрашивает о Keycloak или другом пакете, который вы не заказывали.** Нажмите Ctrl-C и создайте `Package` из манифеста, приведённого выше. Если вы уже ответили на вопросы, посмотрите, что создано, командой `kubectl get packages` и удалите то, чего на платформе раньше не было, например:

```bash
kubectl delete packages.cozystack.io cozystack.keycloak-operator cozystack.keycloak
```

Не используйте для этого `cozypkg del`. Вместе с Keycloak эта команда удаляет все пакеты, у которых он указан в зависимостях, а среди них `cozystack.cozystack-engine` — ядро платформы.

**Каталог подключён, но приложения не появляются.** Посмотрите на загрузку, каталог и пакет в таком порядке:

```bash
kubectl -n cozy-system get ocirepository tap-misogynetes-catalog
kubectl get packagesource misogynetes.apps
kubectl get package misogynetes.apps
```

У первого, у которого в столбце `READY` стоит не `True`, причина написана в столбце `STATUS`. Если пакета нет, значит, выполнена только команда `tap`: создайте `Package`.

**`kubectl apply` отвечает `no matches for kind` или `the backend attempted to redirect this request`.** API-сервер Cozystack перезапускается; это происходит каждый раз, когда приложения добавляют или убирают. Повторите команду через несколько минут.

**Заказ отклонён с ошибкой `Forbidden`.** Вашей роли в тенанте недостаточно. Роли `admin` доступны только приложения из состава Cozystack; попросите роль `super-admin` или используйте kubeconfig тенанта.

**Заказ не переходит в состояние готовности.** Причина написана в его условиях:

```bash
kubectl -n tenant-example get misogynetes.apps.cozystack.io demo -o jsonpath='{range .status.conditions[*]}{.type}={.status}: {.message}{"\n"}{end}'
```

**Заказ готов, но в кластере ничего не появляется.** Проверьте имя в поле `cluster`: заказ с неверным именем не завершается ошибкой. Причину администратор увидит в списке релизов:

```bash
kubectl -n tenant-example get helmreleases
```

```text
could not get KubeConfig secret 'tenant-example/kubernetes-apps-admin-kubeconfig'
```

**Вебхук ничего не говорит.** Если все поды в пространстве имён здоровы, говорить ему не о чем. В остальных случаях проверьте метку пространства имён и под вебхука:

```bash
kubectl get namespace shop --show-labels
kubectl get pods --all-namespaces -l app.kubernetes.io/name=misogynetes
```

Он молчит и тогда, когда вы уже слышали его в этом пространстве имён в последние пять минут, когда изменение вносит сервисный аккаунт и когда на ответ ему нужно больше трёх секунд: в этом случае API-сервер продолжает работу без него.

**Вебхук отклоняет любое изменение.** У пространства имён стоит метка `misogynetes.dev/mode=enforce`, и с одним из подов в нём что-то не так. Выполните команду `kubectl annotate` из текста отказа, почините под или снимите метку командой `kubectl label namespace shop misogynetes.dev/mode-`.

**Helm или под не может скачать образ с ghcr.io.** Всё, что здесь используется, открыто и не требует входа. Но если на вашем компьютере сохранился просроченный вход, реестр ответит отказом. Удалите его командами `helm registry logout ghcr.io` и `docker logout ghcr.io`.

**`kubectl port-forward` сообщает, что адрес уже используется.** Порт 8080 на вашем компьютере занят другой программой. Возьмите другой, например `18080:80`, и откройте <http://localhost:18080>.

**`misogynectl` ведёт себя как обычный `kubectl`.** Так задумано для конвейеров и скриптов: сатира включается только в терминале. Это меняет переменная `MISOGYNETES=always`.
