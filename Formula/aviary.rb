# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.145'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.145/aviary_v1.0.145_darwin_arm64.tar.gz'
      sha256 'fdb6fc2dc360e230e55c575ddddd82c33ca51592533bdcd7bbc99ae1117ab88c'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.145/aviary_v1.0.145_darwin_amd64.tar.gz'
      sha256 '72e11ae8648949f38252ed8be56896389222bfd749d1a3dab3dca2ee09651d17'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.145/aviary_v1.0.145_linux_arm64.tar.gz'
      sha256 '2d48a2c442f287bef6f38de74e721ec80f20638464323d8ef0277ab4f431120e'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.145/aviary_v1.0.145_linux_amd64.tar.gz'
      sha256 'd9b5e20e695ed1b26948e68a5a0661a52bff22988b343a7497633a93cce4dfb4'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
