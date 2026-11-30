# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.49'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.49/aviary_v1.0.49_darwin_arm64.tar.gz'
      sha256 '98af97ccb6d4ef8476e04ee2e0f737dedaa7e2b597249382695fbef1c734d18f'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.49/aviary_v1.0.49_darwin_amd64.tar.gz'
      sha256 'a2293eed3599617d5dcd44b96148ff825f91eed2cd6d6d74e3ed95e22bb4c09a'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.49/aviary_v1.0.49_linux_arm64.tar.gz'
      sha256 'da6bed38b32b183149eb0f2bfc0f76b3e5fb4e034c9d2a9d705af04f59e75bf5'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.49/aviary_v1.0.49_linux_amd64.tar.gz'
      sha256 '7df055a2cb55b945cc12b7c02a3f393bd573556cd23520ff38dd6fe55ab7517c'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
