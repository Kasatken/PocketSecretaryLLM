import 'package:material_ui/material_ui.dart';

import '../../app_scope.dart';
import '../../design/fabric.dart';
import '../../design/pressable.dart';
import '../../design/typography.dart';
import 'pocket_controller.dart';

/// Поле ввода на открытом кармане и кнопка отправки.
class Composer extends StatelessWidget {
  const Composer({super.key});

  @override
  Widget build(BuildContext context) {
    final pocket = context.services.pocket;
    final fabric = context.fabric;
    pocket.field.threadColor = fabric.thread;
    return ListenableBuilder(listenable: pocket, builder: (context, _) => _row(pocket, fabric));
  }

  Widget _row(PocketController pocket, Fabric fabric) => Row(
    crossAxisAlignment: CrossAxisAlignment.end,
    children: [
      if (pocket.slot case final slot?)
        Padding(
          padding: const EdgeInsets.only(right: 4, bottom: 6),
          child: InputChip(
            label: Text(slot.label(DateTime.now())),
            onDeleted: pocket.dropSlot,
            deleteButtonTooltipMessage: 'Убрать день и время',
            labelStyle: TextStyle(color: fabric.thread, fontWeight: FontWeight.w600),
            deleteIconColor: fabric.thread,
            backgroundColor: fabric.denimHigh,
            side: BorderSide.none,
          ),
        ),
      Expanded(
        child: TextField(
          controller: pocket.field,
          focusNode: pocket.focus,
          minLines: 1,
          maxLines: 5,
          maxLength: 4000,
          cursorColor: fabric.thread,
          textCapitalization: TextCapitalization.sentences,
          textInputAction: TextInputAction.send,
          onSubmitted: (_) => pocket.submit(),
          // Клавиатура остаётся на месте, даже если карман ответил ошибкой.
          onEditingComplete: () {},
          style: TextStyle(color: fabric.onDenim, fontSize: 18, height: 1.3),
          decoration: InputDecoration(
            hintText: 'Что нужно сделать?',
            hintStyle: TextStyle(color: fabric.onDenim2),
            counterText: '',
            border: InputBorder.none,
            contentPadding: const EdgeInsets.symmetric(horizontal: 8, vertical: 14),
          ),
        ),
      ),
      if (pocket.text.isNotEmpty) _SendButton(pocket: pocket),
    ],
  );
}

class _SendButton extends StatelessWidget {
  const _SendButton({required this.pocket});

  final PocketController pocket;

  @override
  Widget build(BuildContext context) {
    final fabric = context.fabric;
    final isBusy = pocket.work != PocketWork.idle;
    final count = pocket.drafts.length;
    final label = switch (pocket.work) {
      PocketWork.planningWithAi => 'Думаю…',
      _ when pocket.needsAi => 'Разложить',
      _ => count > 1 ? 'Добавить $count' : 'Добавить',
    };
    return Pressable(
      onTap: isBusy ? null : pocket.submit,
      child: Container(
        height: 46,
        margin: const EdgeInsets.only(left: 8, bottom: 3),
        padding: const EdgeInsets.symmetric(horizontal: 16),
        decoration: BoxDecoration(color: fabric.thread, borderRadius: BorderRadius.circular(14)),
        child: Row(
          children: [
            // Кружок крутится, только пока дело добавляется, — это мгновение. ИИ думает долго, там он садил бы батарею.
            if (pocket.work == PocketWork.adding)
              SizedBox.square(dimension: 18, child: CircularProgressIndicator(strokeWidth: 2.5, color: fabric.onThread))
            else
              Icon(
                pocket.needsAi || isBusy ? Icons.auto_awesome_rounded : Icons.arrow_upward_rounded,
                size: 20,
                color: fabric.onThread,
              ),
            const SizedBox(width: 6),
            Text(label, style: displayStyle(23, color: fabric.onThread)),
          ],
        ),
      ),
    );
  }
}
