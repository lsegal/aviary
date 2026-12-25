# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.316'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.316/aviary_v1.0.316_darwin_arm64.tar.gz'
      sha256 'd1b968ef518d59d62d7af64373a6160e79d920567e643e4e2e2057bcc2efeb2b'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.316/aviary_v1.0.316_darwin_amd64.tar.gz'
      sha256 '4ceff48a72623405a05b035f15e91e4203a324d21c4c1716f9a80bf3e903a12b'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.316/aviary_v1.0.316_linux_arm64.tar.gz'
      sha256 '9ba3d7d487e31287a08a78ba4cf41f0096279eef42c9c3dbdc6a80685dc25f28'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.316/aviary_v1.0.316_linux_amd64.tar.gz'
      sha256 'a381789a34c323d385f1cf24ab862b8ec5b98b29adb60c68068006174961b7c4'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
