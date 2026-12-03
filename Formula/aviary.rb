# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.73'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.73/aviary_v1.0.73_darwin_arm64.tar.gz'
      sha256 '8f5f0122ff8741f5d99873fcf03b9f54e485b5118ab69a665516c432da4c74ff'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.73/aviary_v1.0.73_darwin_amd64.tar.gz'
      sha256 '30d72d817f8d26e03b26894e80f86b466d0f0fd90f3b85e7500251b2d93528bc'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.73/aviary_v1.0.73_linux_arm64.tar.gz'
      sha256 '1b0737af895c19ac8ca4eb3223e7dbae184ac11eefc679be3129169637f78755'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.73/aviary_v1.0.73_linux_amd64.tar.gz'
      sha256 '00d1ec495a8f0b711cc9af4b5de045581819c52331d886a6ee997b51c0e744d8'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
