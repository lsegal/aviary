# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.267'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.267/aviary_v1.0.267_darwin_arm64.tar.gz'
      sha256 'b987e3ebf29cf925520abbea4e0d0f9529c4e9bdbc4f637655cd53fc5350f52e'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.267/aviary_v1.0.267_darwin_amd64.tar.gz'
      sha256 'f14d1ec3451bbf85cd54d8ea45fa6c67e028518b2e54b60c6f096ef9e94cc6dd'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.267/aviary_v1.0.267_linux_arm64.tar.gz'
      sha256 '285cd82222c49c46b4245375aec37467174c41e9fa4aa9b98250a5221c101532'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.267/aviary_v1.0.267_linux_amd64.tar.gz'
      sha256 'ac20aa6ca2dc1e4e95e72bd7098fe2b64b70f9443aa8aa97ac13552807dd5064'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
