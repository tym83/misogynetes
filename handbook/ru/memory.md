# Что она помнит

## Она помнит

```text
$ misogynectl delete deployment web
This is just like March 3 at 14:02, when you deleted deployment/api (prod). 😔
deployment.apps "web" deleted from default namespace

$ misogynectl get pods
Do you know what day it is? A year ago today you deleted deployment/api (prod). 📅

$ misogynectl remember
Everything. With dates:
  • 2026-03-03 14:02:11 CET: deployment/api (prod)

$ misogynectl forgive-me
Fine. Forgotten, all of it. But I'll remember that you asked me to. 🙂
(1 deletion erased from her memory; the one thing she keeps is when you asked: today at 14:20)
```

Когда вы удаляете что-нибудь через неё, она записывает то, что kubectl назвал удалённым: тип, имя, контекст и время, и больше ничего. Пробные запуски (dry run) не учитываются. Она вспоминает об удалении, если вы снова удаляете то же самое, изредка перед другими изменениями (не чаще раза в 10 минут) и в годовщины: через один, три и шесть месяцев и каждый год день в день. Даты всегда настоящие, поэтому `misogynectl remember` заодно отвечает на вопрос «когда мы это удалили?».

Запись об удалении хранится 400 дней, а всего хранится не больше 500 последних записей. Команда `misogynectl forgive-me` сразу стирает их все из файла, что бы она при этом ни говорила. Остаётся только время, когда вы об этом попросили.

## «Кто она?»

```text
$ misogynectl config use-context prod
Switched to context "prod".
$ misogynectl delete deployment web
Who is staging-eu? You were with her at 14:02. 🤨
(careful: this `delete` is for prod; your last command went to staging-eu)
deployment.apps "web" deleted from default namespace
```

От этой ревности есть польза: она замечает, что команда уходит не в тот контекст, что предыдущая, как бы вы его ни сменили — через `config use-context`, `KUBECONFIG` или `--context`. Говорит она об этом при переключении (для команд чтения — не чаще раза в 10 минут) и обязательно перед первой командой, которая что-то меняет в течение часа после него. Контексты и время настоящие. Если такого контекста в kubeconfig нет или у команды указан собственный `--server` или `--cluster`, разбираться она предоставляет kubectl. Адрес сервера и пользователя из kubeconfig она никогда не показывает, а если в имени контекста есть номер учётной записи, IP-адрес или порт, убирает их.

## Другие администраторы

Время от времени она даёт понять, что внимание ей уделяете не только вы:

```text
$ misogynectl get pods
helm was here at 05:39. He upgraded deployment/web. 😌 We rolled out together.
NAME    READY   STATUS    RESTARTS   AGE
web-1   1/1     Running   0          1d

$ misogynectl who
Nobody. Just a friend. 🙂
$ misogynectl who
Fine. Since you're SO interested. In the last 24 hours:
  • deployment/web: kubectl-edit (Update) at 2026-10-04 06:29:12 +05, spec.replicas
  • deployment/web: helm (Update) at 2026-10-04 05:39:12 +05, spec.template
```

Каждое слово здесь правда. Она берёт это из `managedFields` тех Deployment, которые её наблюдатель и так читает: какая программа внесла изменение (helm, argocd, flux, `kubectl edit` и другие), какой операцией, когда и какие поля затронула на два уровня вглубь (`spec.replicas`, `spec.template`), но без значений. Компоненты самого кластера, например kubelet и kube-controller-manager, для неё не ухажёры, а семья. Ваши изменения через `misogynectl` она не упоминает. Если в ту же минуту кто-то другой сделал изменение через kubectl, отличить его от вашего нельзя, и оно тоже не попадает в список. Заговаривает она об этом не чаще раза в 30 минут и только если такое изменение было за последние сутки. На второй вопрос `misogynectl who` она отвечает полным списком, и он пригодится, когда вы ищете, кто изменил кластер в обход манифестов.
