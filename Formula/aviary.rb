# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.352'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.352/aviary_v1.0.352_darwin_arm64.tar.gz'
      sha256 '4008813a4bd0bbd8ce00a89f07e74f081c25735f6b3151efe7aff27b8ebb5ede'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.352/aviary_v1.0.352_darwin_amd64.tar.gz'
      sha256 'ab4d5ce824bd7dd3b3b55357f07c6699bc376de677b9a5bba5715882a6422d8a'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.352/aviary_v1.0.352_linux_arm64.tar.gz'
      sha256 '9fe39278e464e254452d41cf002f0534ca008682a25ad22567bdb92c197b59fb'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.352/aviary_v1.0.352_linux_amd64.tar.gz'
      sha256 '0d36b8ace5be85b832c94d71b0b28b30950fec2fe10f59c4591417e44d56ca9d'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
