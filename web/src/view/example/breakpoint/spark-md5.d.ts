declare module 'spark-md5' {
  class ArrayBufferHasher {
    append(buffer: ArrayBuffer): ArrayBufferHasher
    end(raw?: boolean): string
  }

  const SparkMD5: { ArrayBuffer: typeof ArrayBufferHasher }
  export default SparkMD5
}
