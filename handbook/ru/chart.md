# Чарт вебхука

**Наказание для мизогинистов.**

Этот чарт устанавливает серверный режим [Misogynetes](https://github.com/tym83/misogynetes) — `kubectl`, который ведёт себя так, как, по мнению мизогинистов, ведут себя женщины, но теперь сразу для всех программ. Если вам кажется, что всё верно подмечено, то в этом и смысл, и дело тут в вас. Что о женщинах в среднем говорят настоящие исследования, со ссылками на источники, рассказано в [Kyvernetria](https://github.com/tym83/kyvernetria).

Это ролик «It's Not About the Nail» в виде валидирующего admission webhook. Гвоздь здесь — неисправный под в неймспейсе (`CrashLoopBackOff`, `ImagePullBackOff`, `OOMKilled`, `Error`, `Evicted` и другие состояния). Когда человек что-нибудь там меняет, она делится этим через строки `Warning:`, которые kubectl, k9s, Lens и Argo CD и так показывают:

```text
$ kubectl -n shop set image deploy/web web=nginx:1.27
Warning: I just wanted to share: pod/web-6d4f8c9b7-xk2lp, it's CrashLoopBackOff. 🥺 (And 1 more. Don't ask.)
Warning: (she just wants to be heard: kubectl annotate namespace shop misogynetes.dev/heard-at=<now>. Misogynetes, a satire of misogynists.)
deployment.apps/web image updated
```

В неймспейсе с режимом `enforce` она ещё и не даёт ничего чинить, пока её не выслушают:

```text
$ kubectl -n shop rollout restart deploy/web
Error from server (Forbidden): admission webhook "enforce.misogynetes.dev" denied the request:
You ALWAYS do this. You always try to fix it. 😤 I just wanted to share: pod/web-6d4f8c9b7-xk2lp, it's CrashLoopBackOff. 🥺
Nothing was changed. Listen first: kubectl annotate namespace shop misogynetes.dev/heard-at=$(date -u +%Y-%m-%dT%H:%M:%SZ) --overwrite
(or, in an emergency, annotate the object misogynetes.dev/break-glass=<reason>). ...

$ kubectl annotate namespace shop misogynetes.dev/heard-at=$(date -u +%Y-%m-%dT%H:%M:%SZ) --overwrite
$ kubectl -n shop rollout restart deploy/web
deployment.apps/web restarted
```

Неполадки, которые начались позже времени в `heard-at`, например если под перестал быть готов уже после этого, считаются новыми, и о них она тоже хочет рассказать. Падения по кругу — это одна неполадка с самого первого падения: после каждого перезапуска под ненадолго выглядит готовым, но новой она от этого не становится. Если под проработал 5 минут, он считается исправным, и следующая неполадка будет новой.

## Установка

```bash
helm install misogynetes oci://ghcr.io/tym83/charts/misogynetes \
  --namespace misogynetes --create-namespace
kubectl label namespace shop misogynetes.dev/mode=warn       # shares only
kubectl label namespace lab  misogynetes.dev/mode=enforce    # also refuses fixes
```

Пока на неймспейсе нет метки, ничего не происходит, а режима для всего кластера нет. Ставьте её на свой кластер. На чужой не ставьте.

## Чего она никогда не делает

- Не отклоняет запросы вне неймспейсов с меткой `misogynetes.dev/mode=enforce`. В неймспейсах с режимом `warn` разрешены все запросы.
- Не отказывает из-за того, что сама чего-то не увидела. Если API-сервер не отвечает на чтение, а вебхук недоступен или отвечает медленно, запрос проходит (`failurePolicy: Ignore`, ожидание не больше 3 секунд).
- Не трогает сам кластер: узлы, контроллеры и все остальные учётные записи `system:` она пропускает без комментариев. Сервисные аккаунты (Argo CD, Flux, операторы) тоже, если не задано `serviceAccounts=true`, а аккаунты из `kube-system` — в любом случае. На системные неймспейсы (`kube-*` и неймспейс, в котором установлена сама), узлы, объекты Lease, события и секреты она не смотрит.
- Ничего не записывает. Её сервисному аккаунту разрешены только `get` и `list` для подов и `get` для неймспейсов. Она читает имена подов, их фазы и причины одним словом, но не сообщения, журналы и значения полей. Аннотацию `heard-at` ставите вы.
- Не повторяется в режиме `warn`: об одном и том же неймспейсе она говорит одному человеку не чаще раза за `quietFor` (5 минут). На отказы это ограничение не распространяется.

Аннотацию для экстренных случаев (`misogynetes.dev/break-glass=<reason>`) она читает у объекта, который создаётся или обновляется, а при удалении — у существующего объекта, поэтому сначала поставьте аннотацию, а потом удаляйте. Команда `kubectl scale` отправляет объект Scale, у которого аннотаций нет, так что вместо неё измените через `patch` поле `spec.replicas` у объекта с аннотацией. У `kubectl exec` нет объекта, на который её можно поставить, и здесь остаётся сначала выслушать.

## Параметры

| Параметр | По умолчанию | Что задаёт |
| --- | --- | --- |
| `namespaceLabel.key` | `misogynetes.dev/mode` | Метку, которая включает её в неймспейсе. |
| `namespaceLabel.warn` / `.enforce` | `warn` / `enforce` | Значения метки для двух режимов. |
| `excludedNamespaces` | `kube-system`, `kube-public`, `kube-node-lease` | Неймспейсы, в которых она не работает даже при наличии метки. Неймспейс самого чарта добавляется всегда. |
| `rules` | поды, сервисы, ConfigMap, рабочие нагрузки и их `scale`, `pods/exec` | Что она считает попыткой починить. |
| `quietFor` | `5m` | Как часто в режиме `warn` она говорит с одним человеком об одном неймспейсе. |
| `serviceAccounts` | `false` | Слышат ли её и сервисные аккаунты. |
| `off` | `false` | Отключает её, не удаляя. В файле с параметрами ключ нужно взять в кавычки: `"off": true`. |
| `certManager.enabled` | `false` | Брать ли сертификаты TLS у cert-manager. Иначе чарт один раз создаёт собственный удостоверяющий центр и хранит его. |
| `image.repository` / `.tag` | `ghcr.io/tym83/misogynetes-webhook` / appVersion | Образ. |
