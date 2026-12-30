# Misogynetes в Cozystack

[Cozystack](https://cozystack.io) — платформа для построения облаков, которая устанавливает приложения из каталогов. В этой папке лежит каталог Misogynetes, в нём четыре приложения:

| Приложение | Что получает тенант |
| --- | --- |
| `Misogynetes` | Admission-вебхук в одном из своих кластеров Kubernetes |
| `MisogynetesHandbook` | Этот справочник в виде сайта, который работает у тенанта |
| `MisogynetesLab` | Шесть упражнений с `misogynectl`, которые выполняются в браузере |
| `MisogynetesWorkbench` | Все три приложения сразу, одним заказом |

## Подключить каталог

Каталог один раз подключает администратор кластера. Каталог — это OCI-артефакт, а его тег служит номером версии. Первый релиз с каталогом — v0.4.0.

```bash
cozypkg tap oci://ghcr.io/tym83/misogynetes/catalog:v0.4.2
kubectl apply -f - <<EOF
apiVersion: cozystack.io/v1alpha1
kind: Package
metadata:
  name: misogynetes.apps
spec:
  variant: default
EOF
```

Для команды `tap` нужна программа `flux`. Заказывать приложения из подключённого каталога может роль `super-admin` тенанта. Как установить обе программы и чего ждать от `cozypkg add`, рассказывает [инструкция по установке](../INSTALL.ru.md).

Команда `tap` подписи не проверяет. Каталог и образ с упражнениями подписывает workflow релиза, постоянный ключ для этого не нужен, а проверить подпись можно самостоятельно:

```bash
cosign verify ghcr.io/tym83/misogynetes/catalog:v0.4.2 \
  --certificate-identity https://github.com/tym83/misogynetes/.github/workflows/publish.yml@refs/heads/main \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com
```

Чтобы обновить каталог, выполните `tap` ещё раз с новым тегом.

## Установить вебхук

Закажите `Misogynetes` в панели Cozystack или примените манифест в неймспейсе тенанта. В поле `cluster` указывают имя кластера Kubernetes из того же тенанта:

```yaml
apiVersion: apps.cozystack.io/v1alpha1
kind: Misogynetes
metadata:
  name: demo
  namespace: tenant-example
spec:
  cluster: apps
```

Теперь она работает в кластере, в неймспейсе `misogynetes-demo`, но её пока никто не слышит. Чтобы это изменить, поставьте метку на неймспейс, используя kubeconfig этого кластера. В примере под не может скачать свой образ:

```text
$ kubectl label namespace catalog-shop misogynetes.dev/mode=warn
namespace/catalog-shop labeled
$ kubectl -n catalog-shop scale deployment web --replicas=2
Warning: Can I just tell you something? pod/web-7df98d4c4-r9d7z: it's ImagePullBackOff. And it never stops. 😔
Warning: (she just wants to be heard: kubectl annotate namespace catalog-shop misogynetes.dev/heard-at=<now>. Misogynetes, a satire of misogynists.)
deployment.apps/web scaled
```

С меткой `misogynetes.dev/mode=enforce` она ещё и отклоняет изменения, которые вносят люди, пока её кто-нибудь не выслушает:

```text
$ kubectl label --overwrite namespace catalog-shop misogynetes.dev/mode=enforce
namespace/catalog-shop labeled
$ kubectl -n catalog-shop scale deployment web --replicas=3
Error from server (Forbidden): admission webhook "enforce.misogynetes.dev" denied the request: Stop trying to fix it! 🔨😭 You know pod/web-7df98d4c4-r9d7z? it's ImagePullBackOff. I don't need you to fix it. I just need you to listen. 🫶 Nothing was changed. Listen first: ...
$ kubectl annotate namespace catalog-shop misogynetes.dev/heard-at=$(date -u +%Y-%m-%dT%H:%M:%SZ) --overwrite
namespace/catalog-shop annotated
$ kubectl -n catalog-shop scale deployment web --replicas=3
deployment.apps/web scaled
```

Состояние неймспейса она читает не чаще раза в 10 секунд, поэтому аннотация может сработать с такой задержкой.

Включайте `enforce` там, где отклонённое изменение никому не навредит. В экстренном случае аннотация `misogynetes.dev/break-glass=<reason>` на объекте пропускает изменения этого объекта. Что проходит всегда, например запросы нод, контроллеров и сервисных аккаунтов, перечислено в [README чарта](../charts/misogynetes/README.md).

| Параметр | По умолчанию | Что означает |
| --- | --- | --- |
| `cluster` | обязателен | Имя кластера Kubernetes, как его показывает панель. |
| `silent` | `false` | Заставить её замолчать, не удаляя. |
| `serviceAccounts` | `false` | Её слышат и сервисные аккаунты, например Argo CD и Flux, а в неймспейсах с `enforce` она отклоняет и их изменения. |
| `quietFor` | `5m` | Как долго в режиме `warn` она не говорит одному и тому же человеку об одном и том же неймспейсе. |
| `timeoutSeconds` | `3` | Сколько секунд API-сервер ждёт её ответа, от 1 до 5. |

## Почему установка устроена так

Misogynetes состоит из команды и admission-вебхука. Команду ставят на свой компьютер. Вебхук должен работать в том кластере, с пользователями которого он разговаривает, поэтому приложение устанавливает его в кластер тенанта и никогда не трогает управляющий кластер.

Точно так же Cozystack устанавливает в кластеры тенантов собственные дополнения. Приложение создаёт в тенанте один `HelmRelease`. Flux читает секрет `kubernetes-<cluster>-admin-kubeconfig` и устанавливает чарт вебхука в тот кластер, на который указывает этот секрет. Сам чарт лежит в [charts/misogynetes](../charts/misogynetes/README.md). При публикации он копируется в каталог, а отдельная проверка сверяет копию с оригиналом.

Чтобы понять, что не так, ей нужно читать поды и неймспейсы. Чарт даёт ей это право только внутри кластера тенанта, а права что-либо менять у неё нет.

## Если вебхук сломался

Неисправный вебхук пропускает все изменения: у него `failurePolicy: Ignore`, и в приложении нет параметра, который это меняет. Отклонить изменение она может, только пока работает, и только в неймспейсе с меткой `enforce`. В песочнице мы ломали её разными способами и каждый раз создавали ConfigMap в неймспейсе с `enforce` и неисправным подом, где исправный вебхук отказал бы:

| Что случилось с вебхуком | Что стало с ConfigMap |
| --- | --- |
| Пропал её под | Создан за 139 мс |
| Она принимала соединения и не отвечала | Создан за 3,1 с, после таймаута в 3 с |
| У неё отобрали право читать поды | Создан за 102 мс |
| Кто-то удалил её неймспейс | Создан за 121 мс |

При удалении приложения из кластера удаляются вебхук и его роль, а пустой неймспейс остаётся. Если неймспейс до этого удалили вручную, вместе с ним пропали и данные Helm о релизе, поэтому объекты уровня кластера останутся. Они ничему не мешают, и их можно удалить:

```bash
kubectl delete validatingwebhookconfiguration,clusterrole,clusterrolebinding misogynetes-demo
```

Порядок удаления не важен. Когда удаляют приложение Kubernetes, Cozystack сначала удаляет релизы, у которых имя этого кластера стоит в метке `cozystack.io/target-cluster-name`, и у нашего релиза она есть. Если секрета с kubeconfig уже нет, релиз удаляется без попытки связаться с кластером.

## Установить упражнения и справочник

Приложениям `MisogynetesLab` и `MisogynetesHandbook` не нужны никакие параметры. Если указать `host`, они откроются по вашему адресу, а сертификат выпустит cert-manager. Без этого параметра пробросьте порт сервиса. Вот пример для упражнений с именем `demo`:

```bash
kubectl -n tenant-example port-forward service/misogynetes-lab-demo 8080:80
```

У приложения `MisogynetesWorkbench` три параметра: `cluster`, `labHost` и `handbookHost`. Без `cluster` оно установит только упражнения и справочник.

В упражнениях работает сам `misogynectl`, собранный в WebAssembly. В браузере нет ни `kubectl`, ни кластера, поэтому страница их имитирует: объекты сохраняются, деплойменты раскатываются, поды падают и восстанавливаются по расписанию, а команда `sleep` переводит часы. Контейнеры при этом не запускаются, и вебхука в упражнениях нет. Те же [упражнения](https://tym83.github.io/misogynetes/lab/) опубликованы на GitHub Pages.

## Разработка каталога

```bash
make -C marketplace gen     # после изменений в appdefs.yaml или values.schema.json
make -C marketplace check   # собрать каталог, проверить его, сломать и убедиться, что проверки это видят
tools/build-site.sh _site   # упражнения и справочник
```

Скрипт [tools/sandbox-e2e.sh](../tools/sandbox-e2e.sh) устанавливает приложения в тенант ещё до публикации. За пределами неймспейса тенанта он ничего не создаёт, поэтому `cozypkg tap` и панель Cozystack он не проверяет.

Релиз выпускают в два шага. Сначала тег `vX.Y.Z`, как и раньше, публикует образ вебхука и его чарт. Затем из ветки `main` вручную запускают workflow `publish` с этим тегом, и он публикует и подписывает каталог и образ с упражнениями. Запускать его нужно из `main`, потому что в подписи указана ветка, а запись в [index](index/misogynetes.yaml) рассчитана на одну и ту же подпись для всех версий.
