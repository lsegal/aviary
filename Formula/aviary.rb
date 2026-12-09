# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.138'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.138/aviary_v1.0.138_darwin_arm64.tar.gz'
      sha256 '148fd468f41157d1500b897c7f9684d37a791b280103485f0d5bf139b63d15b8'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.138/aviary_v1.0.138_darwin_amd64.tar.gz'
      sha256 '213369a809bd12eeeedc98c39119dc1f31dfa924d76ccfa79a000050dad7bdbd'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.138/aviary_v1.0.138_linux_arm64.tar.gz'
      sha256 '3c23c018127f01c6d4d0e816e46bd538673475a9f26a473af30750dfb29a1748'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.138/aviary_v1.0.138_linux_amd64.tar.gz'
      sha256 'ba142210ea401caaf8eadb231dd18481082d65431670e383ebf8eab3acc9fcf6'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
