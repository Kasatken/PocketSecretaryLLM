import 'package:material_ui/material_ui.dart';
import 'package:url_launcher/url_launcher.dart';

import '../../api/api_error.dart';
import '../../app_scope.dart';
import '../../config.dart';
import '../../design/brand.dart';
import '../../design/fabric.dart';
import '../../design/fabric_background.dart';
import '../../design/typography.dart';

/// Вход и регистрация — один листок с двумя сторонами.
class SignInScreen extends StatefulWidget {
  const SignInScreen({super.key});

  @override
  State<SignInScreen> createState() => _SignInScreenState();
}

class _SignInScreenState extends State<SignInScreen> {
  final _form = GlobalKey<FormState>();
  final _name = TextEditingController();
  final _email = TextEditingController();
  final _password = TextEditingController();

  bool _isCreating = false;
  bool _isPasswordVisible = false;
  bool _agreesToPrivacy = false;
  bool _agreesToPersonalData = false;
  bool _isBusy = false;
  String? _error;

  @override
  void dispose() {
    _name.dispose();
    _email.dispose();
    _password.dispose();
    super.dispose();
  }

  Future<void> _submit() async {
    if (_isBusy || !_form.currentState!.validate()) return;
    if (_isCreating && !(_agreesToPrivacy && _agreesToPersonalData)) {
      setState(() => _error = 'Чтобы создать аккаунт, отметьте оба согласия.');
      return;
    }
    setState(() {
      _isBusy = true;
      _error = null;
    });
    final services = context.services;
    try {
      // Дальше ведёт App: он откроет приложение, как только появится вошедший человек.
      if (_isCreating) {
        await services.session.register(
          name: _name.text,
          email: _email.text,
          password: _password.text,
          timezone: services.timezone,
        );
      } else {
        await services.session.signIn(email: _email.text, password: _password.text);
      }
    } on ApiError catch (error) {
      if (mounted) setState(() => _error = error.message);
    } finally {
      if (mounted) setState(() => _isBusy = false);
    }
  }

  void _turnOver() => setState(() {
    _isCreating = !_isCreating;
    _error = null;
  });

  @override
  Widget build(BuildContext context) => Scaffold(
    body: FabricBackground(
      child: SafeArea(
        child: Center(
          child: SingleChildScrollView(
            padding: const EdgeInsets.all(20),
            child: ConstrainedBox(
              constraints: const BoxConstraints(maxWidth: 420),
              child: Column(
                children: [
                  const Brand(),
                  const SizedBox(height: 16),
                  _paper(context),
                  const SizedBox(height: 12),
                  TextButton(
                    onPressed: _isBusy ? null : _turnOver,
                    style: TextButton.styleFrom(foregroundColor: context.fabric.action),
                    child: Text(_isCreating ? 'Уже есть аккаунт? Войти' : 'Впервые здесь? Создать аккаунт'),
                  ),
                ],
              ),
            ),
          ),
        ),
      ),
    ),
  );

  Widget _paper(BuildContext context) => Material(
    color: Paper.color,
    elevation: 12,
    borderRadius: BorderRadius.circular(26),
    child: Padding(padding: const EdgeInsets.all(22), child: _fields(context)),
  );

  Widget _fields(BuildContext context) => Form(
    key: _form,
    child: AutofillGroup(
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        spacing: 16,
        children: [
          Text(
            _isCreating ? 'Новый аккаунт' : 'Вход',
            style: displayStyle(52, color: Paper.ink, weight: FontWeight.w900),
          ),
          if (_isCreating)
            TextFormField(
              controller: _name,
              textInputAction: TextInputAction.next,
              textCapitalization: TextCapitalization.words,
              autofillHints: const [AutofillHints.nickname],
              decoration: const InputDecoration(labelText: 'Как к вам обращаться'),
              validator: (value) => (value ?? '').trim().length < 2 ? 'Имя должно быть не короче 2 символов' : null,
            ),
          TextFormField(
            controller: _email,
            keyboardType: TextInputType.emailAddress,
            textInputAction: TextInputAction.next,
            autocorrect: false,
            autofillHints: const [AutofillHints.email],
            decoration: const InputDecoration(labelText: 'Почта'),
            validator: (value) => _emailPattern.hasMatch((value ?? '').trim()) ? null : 'Проверьте адрес почты',
          ),
          TextFormField(
            controller: _password,
            obscureText: !_isPasswordVisible,
            textInputAction: TextInputAction.done,
            onFieldSubmitted: (_) => _submit(),
            autofillHints: [_isCreating ? AutofillHints.newPassword : AutofillHints.password],
            decoration: InputDecoration(
              labelText: 'Пароль',
              helperText: _isCreating ? 'Не короче 8 символов' : null,
              suffixIcon: IconButton(
                onPressed: () => setState(() => _isPasswordVisible = !_isPasswordVisible),
                tooltip: _isPasswordVisible ? 'Скрыть пароль' : 'Показать пароль',
                icon: Icon(_isPasswordVisible ? Icons.visibility_off_outlined : Icons.visibility_outlined),
              ),
            ),
            validator: (value) => (value ?? '').length < 8 ? 'Пароль должен быть не короче 8 символов' : null,
          ),
          if (_isCreating) ...[
            _Consent(
              text: 'Согласен с политикой конфиденциальности',
              document: Site.privacy,
              isGiven: _agreesToPrivacy,
              onChanged: (value) => setState(() => _agreesToPrivacy = value),
            ),
            _Consent(
              text: 'Согласен на обработку персональных данных',
              document: Site.personalData,
              isGiven: _agreesToPersonalData,
              onChanged: (value) => setState(() => _agreesToPersonalData = value),
            ),
          ],
          if (_error case final error?)
            Semantics(
              liveRegion: true,
              child: Text(error, style: const TextStyle(color: Paper.alert, fontSize: 15)),
            ),
          FilledButton(
            onPressed: _submit,
            child: _isBusy
                ? SizedBox.square(
                    dimension: 20,
                    child: CircularProgressIndicator(strokeWidth: 2.5, color: context.fabric.thread),
                  )
                : Text(_isCreating ? 'Создать аккаунт' : 'Войти'),
          ),
        ],
      ),
    ),
  );

  static final _emailPattern = RegExp(r'^[^\s@]+@[^\s@]+\.[^\s@]+$');
}

/// Согласие с документом. Каждое даётся отдельно — так требует закон о персональных данных.
class _Consent extends StatelessWidget {
  const _Consent({required this.text, required this.document, required this.isGiven, required this.onChanged});

  final String text;
  final Uri document;
  final bool isGiven;
  final ValueChanged<bool> onChanged;

  @override
  Widget build(BuildContext context) => CheckboxListTile(
    value: isGiven,
    onChanged: (value) => onChanged(value ?? false),
    controlAffinity: ListTileControlAffinity.leading,
    contentPadding: EdgeInsets.zero,
    title: Text(text, style: const TextStyle(color: Paper.ink, fontSize: 15)),
    secondary: IconButton(
      onPressed: () => launchUrl(document),
      tooltip: 'Прочитать',
      icon: const Icon(Icons.open_in_new_rounded, size: 20),
    ),
  );
}
