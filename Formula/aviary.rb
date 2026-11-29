# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.27'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.27/aviary_v1.0.27_darwin_arm64.tar.gz'
      sha256 '1d84c3f417251b6417c4c29f73d6e7934144bee8f1227d784268a735409d81d5'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.27/aviary_v1.0.27_darwin_amd64.tar.gz'
      sha256 '20240a6d1e36308fa1427672bbbc5906fe811cb1d298162861e273c627762ff1'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.27/aviary_v1.0.27_linux_arm64.tar.gz'
      sha256 '570a5bc0f764729668a6ea720cbbf86243facbb99cf78a2fbd7c991cc8b0c95e'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.27/aviary_v1.0.27_linux_amd64.tar.gz'
      sha256 'cf6ad97a7cf8e3992c812d0dac1a7b3168bab17ac0e0d4a40d1c86aa6e3b4d74'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
