# grpc

backend/contracts/proto/auth/v1/auth.proto — Auth StartRegistration/ConfirmRegistration/Login/Refresh/Logout/Me/Realtime. backend/contracts/proto/workflow/v1/workflow.proto — Survey Current/Interview/Latest/Submit/Input, Assessment Get/Input/Complete. AI выполняет внутренний InterviewAssistant.Focus для подбора вопроса, Signals для разбора текста с согласия, Capabilities для списка доступных функций и использует Assessment при обработке очереди. Пользовательские запросы проходят через Gateway.

Генерация protoc 32.1 + protoc-gen-go 1.36.10 + protoc-gen-go-grpc 1.5.1, module=saya/contracts. Внутренние Input/Complete не публикуются Gateway. Локальная сеть доверенная; production требует TLS и service credentials. USER не может задать user_id через внешние body.

Assessment.History returns completed assessments for the authenticated owner and the weekly deadline. Assessment.SetOutcome stores the report of that owner on suggested help. Assessment.SetDevice registers or removes an Android installation for that owner. Gateway supplies the owner from the authenticated session.

Assessment exposes Appeals, MutateAppeal, Checkout, BindPayoutCard, CardCallback, PaymentCallback and PayoutCallback. Owner identity and moderator privileges are supplied by Gateway after authentication. The service checks current recommendation, ownership and payment signatures.

Support exposes List and Review from backend/contracts/proto/support/v1/support.proto. Gateway checks the ADMIN role before a review request.

Survey and Assessment expose Export, Delete and Erase for the owner supplied by Gateway or Auth. Auth exposes Export and DeleteAccount. Survey.Input and Assessment.Input return NotFound only when the record does not exist: callers treat it as a deletion.
