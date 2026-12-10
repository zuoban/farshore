import { useId, useRef } from "react";
import { PlusIcon, XIcon } from "lucide-react";
import { useDropzone } from "react-dropzone";
import { Alert } from "./components/ui/alert.jsx";
import { Attachment, AttachmentAction, AttachmentActions, AttachmentMedia, AttachmentTrigger } from "./components/ui/attachment.jsx";
import { Button } from "./components/ui/button.jsx";
import { cn } from "./lib/utils.js";

const imageAccept = {
  "image/jpeg": [".jpg", ".jpeg"],
  "image/png": [".png"],
  "image/gif": [".gif"],
  "image/webp": [".webp"],
};

function validateImage(file) {
  if (file.size > 5 * 1024 * 1024) return { code: "file-too-large", message: "单张图片最多 5 MB" };
  const accepted = file.type ? Object.hasOwn(imageAccept, file.type) : /\.(jpe?g|png|gif|webp)$/i.test(file.name);
  if (!file.size || !accepted) return { code: "file-invalid-type", message: "请上传 JPG、PNG、GIF 或 WebP 图片" };
  return null;
}

export function ProductImageUpload({ label, cover, image, error, disabled, onSelect, onError, onRemove }) {
  const errorID = useId();
  const picker = useRef(null);
  const { getRootProps, getInputProps, isDragActive, open } = useDropzone({
    disabled,
    preventDropOnDocument: false,
    noClick: true,
    noKeyboard: true,
    noDragEventsBubbling: true,
    multiple: false,
    validator: validateImage,
    onError: () => onError("无法读取图片，请重新选择"),
    onDrop(accepted, rejected) {
      if (accepted.length + rejected.length > 1) onError("每次只能添加一张图片");
      else if (rejected.length) onError(rejected[0].errors[0].message);
      else if (accepted.length) onSelect(accepted[0]);
      else onError("请拖入一张图片文件");
    },
  });
  const action = `${image ? "更换" : "添加"}${label}`;

  return <>
    <Attachment {...getRootProps()}
      state={error ? "error" : image ? "done" : "idle"}
      className={cn(cover ? "tw:aspect-square tw:w-full" : "tw:h-16 tw:w-18",
        "tw:border-control-line tw:bg-rail",
        isDragActive && "tw:border-accent tw:ring-2 tw:ring-accent tw:ring-offset-2")}>
      <AttachmentMedia>
        {image
          ? <img src={image.url} alt="" draggable={false}
              className={cn("tw:block tw:size-full", cover ? "tw:object-contain" : "tw:object-cover")} />
          : <span aria-hidden="true" className="tw:grid tw:justify-items-center tw:gap-1 tw:text-center tw:text-xs tw:text-body">
              <PlusIcon className="tw:size-4.5" />点击或拖入
            </span>}
      </AttachmentMedia>
      <AttachmentTrigger asChild>
        <Button ref={picker} type="button" variant="ghost" disabled={disabled}
          aria-label={`点击或拖入图片以${action}`} aria-describedby={error ? errorID : undefined}
          title={`${action}（JPG、PNG、GIF、WebP，最大 5 MB）`} onClick={open}
          className="tw:group tw:h-full tw:w-full tw:p-0 tw:hover:bg-transparent">
          {image && <span aria-hidden="true"
            className={cn("tw:absolute tw:inset-x-0 tw:bottom-0 tw:bg-surface tw:py-0.5 tw:text-xs tw:text-ink tw:opacity-0 tw:group-hover:opacity-100 tw:group-focus-visible:opacity-100",
              isDragActive && "tw:opacity-100")}>更换图片</span>}
        </Button>
      </AttachmentTrigger>
      {image && <AttachmentActions>
        <AttachmentAction disabled={disabled} variant="outline" aria-label={`移除${label}`}
          className="image-upload-remove tw:size-7 tw:rounded-sm tw:border-line tw:p-0 tw:text-ink"
          onClick={() => { onRemove(); picker.current.focus(); }}>
          <XIcon />
        </AttachmentAction>
      </AttachmentActions>}
      <input {...getInputProps({ accept: Object.entries(imageAccept).flat(2).join(","), disabled, hidden: true, style: undefined })} />
    </Attachment>
    <p className="tw:mt-2 tw:wrap-anywhere tw:text-[13px] tw:text-body" role="status" hidden={!image?.file}>{image?.file?.name}</p>
    <Alert id={errorID} variant="destructive"
      className="form-error image-error tw:mt-2 tw:block tw:px-2 tw:py-1.5 tw:wrap-anywhere" hidden={!error}>{error}</Alert>
  </>;
}
