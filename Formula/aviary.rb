# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.299'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.299/aviary_v1.0.299_darwin_arm64.tar.gz'
      sha256 'e96828152c983a94128f13ff810db9289778cc18a821b644637bb86483b9a75c'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.299/aviary_v1.0.299_darwin_amd64.tar.gz'
      sha256 'ecb3cff57f2ca13a6ed43996648d3b7fd7798f925632bd96a5342d0e9277ad10'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.299/aviary_v1.0.299_linux_arm64.tar.gz'
      sha256 '970abd51de164dbe1d37939cd5fb79bffa96101b3044ef921bd6ea6037c10e28'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.299/aviary_v1.0.299_linux_amd64.tar.gz'
      sha256 'c518ad9291611bae4c1e7036474ac36c3131da87a914fcbde1b71f298a656021'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
