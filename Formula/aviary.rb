# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.172'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.172/aviary_v1.0.172_darwin_arm64.tar.gz'
      sha256 '13237e0e371dadcc7659269a19f67c20ae991f7a4e2d214b88f23f08921a8c53'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.172/aviary_v1.0.172_darwin_amd64.tar.gz'
      sha256 '2a6b44a8db31565b98762a50e22f3d28cd294d59ee152a8558bcc8c0e5956960'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.172/aviary_v1.0.172_linux_arm64.tar.gz'
      sha256 '524857d255db19b4e1ee04dfb4d1e51489fa4b188c5c48a093e34938e81b60c2'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.172/aviary_v1.0.172_linux_amd64.tar.gz'
      sha256 'c6a0bc89984fcd94ef898586568b256dc21439512edec0b2cb2b6a5df41435d7'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
