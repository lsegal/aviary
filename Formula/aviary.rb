# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.97'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.97/aviary_v1.0.97_darwin_arm64.tar.gz'
      sha256 '16319581556f139bd14542f6b25d954448f3eef37c53c229fe867eeba0d7d88d'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.97/aviary_v1.0.97_darwin_amd64.tar.gz'
      sha256 'cfc6cf7cf5c9fbd0cd7dfb00716887987c75a7148b4759ebee5acc3320724c1b'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.97/aviary_v1.0.97_linux_arm64.tar.gz'
      sha256 '744f7a75be0c2efb9a0ba0305cfc0bb6dc060d66a658b5c1588a548f9a1057d6'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.97/aviary_v1.0.97_linux_amd64.tar.gz'
      sha256 '06dcb1ce94c1ce6cb7925ff27a6b29946c783aa92b74c44744e99a5ba86a54d7'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
